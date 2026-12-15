package person

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// tailnet fakes whois: the node and user behind each tailnet address.
type tailnet map[string]Node

func (t tailnet) Whois(_ context.Context, ip string) (Node, error) {
	n, ok := t[ip]
	if !ok {
		return Node{}, errors.New("not on the tailnet")
	}
	return n, nil
}

var net1 = tailnet{
	"100.64.0.1": {Name: "moya", Login: "ana@example.com"},
	"100.64.0.2": {Name: "grans-phone", Login: "gran@example.com"},
	"100.64.0.3": {Name: "kitchen-pi", Login: "ana@example.com"}, // Ana's Pi, set up as the kitchen screen
	"100.64.0.4": {Name: "lounge-tv", Tags: []string{"tag:tv"}, Login: "tagged-devices"},
	"100.64.0.5": {Name: "nas", Tags: []string{"tag:server"}, Login: "tagged-devices"}, // no rule
}

func house() Household {
	return Household{
		People: []Person{
			{ID: "ana", Name: "Ana", Role: Admin, Logins: []string{"ana@example.com"}, Accounts: map[string]string{"jellyfin": "a1"}},
			{ID: "gran", Name: "Gran", Role: Member, Logins: []string{"gran@example.com"}},
		},
		Devices: []Device{
			{Match: "kitchen-pi", Name: "Kitchen screen", Person: "gran", Shared: true},
			{Match: "tag:tv", Name: "Lounge TV", Person: "gran"},
		},
		Whois: net1,
	}
}

type seen struct {
	code   int
	body   string
	person Person
	device Device
}

func ask(t *testing.T, gate http.Handler, remote, peer string, header map[string]string) seen {
	t.Helper()
	var s seen
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.person, _ = From(r.Context())
		s.device, _ = DeviceFrom(r.Context())
	})
	req := httptest.NewRequest("GET", "/ui", nil)
	req.RemoteAddr = remote
	if peer != "" {
		req.Header.Set("X-Forwarded-For", peer)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	if g, ok := gate.(*Gate); ok {
		g.next = h
	}
	gate.ServeHTTP(rec, req)
	s.code, s.body = rec.Code, rec.Body.String()
	return s
}

func TestGate(t *testing.T) {
	hh := house()
	if err := hh.Check(); err != nil {
		t.Fatal(err)
	}
	g := hh.Gate(nil)
	for _, tc := range []struct {
		name, remote, peer, login string
		code                      int
		id, device                string
		shared                    bool
	}{
		{"own phone through tailscale serve", "127.0.0.1:5123", "100.64.0.2", "gran@example.com", 200, "gran", "", false},
		{"ipv6 loopback", "[::1]:5123", "100.64.0.1", "ana@example.com", 200, "ana", "", false},
		{"a forged earlier hop is ignored", "127.0.0.1:5123", "100.64.0.9, 100.64.0.2", "", 200, "gran", "", false},
		{"Ana's Pi is the kitchen screen, Gran's by default", "127.0.0.1:5123", "100.64.0.3", "ana@example.com", 200, "gran", "Kitchen screen", true},
		{"tagged TV", "127.0.0.1:5123", "100.64.0.4", "", 200, "gran", "Lounge TV", false},
		{"tagged device without a rule", "127.0.0.1:5123", "100.64.0.5", "", 403, "", "", false},
		{"through serve with no peer and no user", "127.0.0.1:5123", "", "", 403, "", "", false},
		{"stranger on the tailnet", "127.0.0.1:5123", "", "someone@example.org", 403, "", "", false},
		{"not on the tailnet", "127.0.0.1:5123", "10.0.0.8", "", 403, "", "", false},
		{"forged headers, straight to the port", "100.64.0.7:5123", "", "ana@example.com", 403, "", "", false},
		{"no headers, straight to the port", "100.64.0.7:5123", "", "", 403, "", "", false},
	} {
		s := ask(t, g, tc.remote, tc.peer, map[string]string{headerLogin: tc.login})
		if s.code != tc.code || s.person.ID != tc.id || s.device.Name != tc.device || s.device.Shared != tc.shared {
			t.Errorf("%s: %d %q %+v", tc.name, s.code, s.person.ID, s.device)
		}
	}
	// No household: a Boldly for one, everyone is the owner.
	if s := ask(t, Household{}.Gate(nil), "100.64.0.7:5123", "", nil); s.code != 200 || s.person.Role != Admin {
		t.Errorf("single = %+v", s)
	}
}

// A shared screen switches to someone else by a one-time code they confirm on their own
// phone, and goes back to its default person when idle, at the most, or when asked.
func TestSwitch(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	hh := house()
	hh.Idle, hh.Max = "10m", "1h"
	hh.Now = func() time.Time { return now }
	g := hh.Gate(nil)
	sw := g.Switches()
	screen := func() seen { return ask(t, g, "127.0.0.1:1", "100.64.0.3", nil) }
	ana, _ := hh.Person("ana")

	kitchen := screen().device
	code, err := sw.Code(kitchen)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := sw.Pending(code); !ok || d.Name != "Kitchen screen" || sw.State(code, kitchen) != CodeWaiting {
		t.Error("a fresh code is not waiting")
	}
	if _, err := sw.Code(Device{Key: "moya"}); err == nil {
		t.Error("a code for a device that is not shared")
	}
	// Confirmed on Ana's phone: the kitchen screen is theirs.
	if d, err := sw.Confirm(code, ana); err != nil || d.Name != "Kitchen screen" {
		t.Fatalf("confirm = %+v, %v", d, err)
	}
	if s := screen(); s.person.ID != "ana" || !s.device.Switched {
		t.Fatalf("after switch: %+v", s)
	}
	if sw.State(code, kitchen) != CodeUsed || sw.State(code, Device{Key: "lounge-tv"}) != CodeGone {
		t.Error("the screen that showed the code sees it used; another device doesn't")
	}
	if _, err := sw.Confirm(code, ana); !errors.Is(err, ErrCode) {
		t.Errorf("reused code = %v", err)
	}
	// Idle: each request keeps it; ten quiet minutes give it back to Gran.
	now = now.Add(9 * time.Minute)
	screen()
	now = now.Add(9 * time.Minute)
	if s := screen(); s.person.ID != "ana" {
		t.Error("reverted while in use")
	}
	now = now.Add(11 * time.Minute)
	if s := screen(); s.person.ID != "gran" || s.device.Switched {
		t.Errorf("idle: %+v", s)
	}
	// The most: an hour, however busy.
	code, _ = sw.Code(kitchen)
	sw.Confirm(code, ana)
	for range 7 {
		now = now.Add(9 * time.Minute)
		screen()
	}
	if s := screen(); s.person.ID != "gran" {
		t.Errorf("past the max: %+v", s)
	}
	// Asked to switch back.
	code, _ = sw.Code(kitchen)
	sw.Confirm(code, ana)
	sw.Back(kitchen)
	if s := screen(); s.person.ID != "gran" {
		t.Errorf("after back: %+v", s)
	}
	// Codes expire in a minute.
	code, _ = sw.Code(kitchen)
	now = now.Add(61 * time.Second)
	if _, err := sw.Confirm(code, ana); !errors.Is(err, ErrCode) || sw.State(code, kitchen) != CodeGone {
		t.Errorf("expired code = %v", err)
	}
	if _, err := sw.Confirm("nope", ana); !errors.Is(err, ErrCode) {
		t.Errorf("unknown code = %v", err)
	}
}

func TestRoles(t *testing.T) {
	if !Admin.Allows(Member) || !Member.Allows(Member) || Member.Allows(Admin) || !Member.Allows("") {
		t.Error("role order")
	}
	for _, r := range []Role{"boss", "guest", ""} {
		if (Household{People: []Person{{ID: "a", Role: r}}}).Check() == nil {
			t.Errorf("role %q accepted", r)
		}
	}
	bad := house()
	bad.Devices = append(bad.Devices, Device{Match: "x", Person: "nobody"})
	if bad.Check() == nil {
		t.Error("a device rule for nobody accepted")
	}
	bad = house()
	bad.Idle = "soon"
	if bad.Check() == nil {
		t.Error("bad idle accepted")
	}
}

// The household as it is set up: an admin, two members with logins (one a passkey login), a
// member with no login yet, and the shared screen landing on a member. Fake logins.
func TestHouseholdAsSetUp(t *testing.T) {
	h := Household{
		People: []Person{
			{ID: "ana", Name: "Ana", Role: Admin, Logins: []string{"ana@github"}, Accounts: map[string]string{"jellyfin": "u-ana"}},
			{ID: "sam", Name: "Sam", Role: Member, Logins: []string{"sam@example.com"}, Accounts: map[string]string{"jellyfin": "u-sam"}},
			{ID: "gran", Name: "Gran", Role: Member, Logins: []string{"house@passkey"}, Accounts: map[string]string{"jellyfin": "u-gran"}},
			{ID: "lou", Name: "Lou", Role: Member},
		},
		Devices: []Device{{Match: "kitchen-pi", Name: "Shared screen", Person: "gran", Shared: true}},
		Whois: tailnet{
			"100.64.1.1": {Name: "ana-phone", Login: "ana@github"},
			"100.64.1.2": {Name: "sam-phone", Login: "sam@example.com"},
			"100.64.1.3": {Name: "hallway", Login: "house@passkey"},
			"100.64.1.4": {Name: "kitchen-pi", Login: "ana@github"}, // on the tailnet as Ana's, set up as Gran's screen
			"100.64.1.5": {Name: "nas", Tags: []string{"tag:server"}},
			"100.64.1.6": {Name: "new-tv", Tags: []string{"tag:tv"}},
		},
	}
	if err := h.Check(); err != nil {
		t.Fatal(err)
	}
	g := h.Gate(nil)
	for peer, want := range map[string]string{"100.64.1.1": "ana", "100.64.1.2": "sam", "100.64.1.3": "gran", "100.64.1.4": "gran"} {
		s := ask(t, g, "127.0.0.1:1", peer, map[string]string{headerLogin: (h.Whois.(tailnet))[peer].Login})
		if s.code != 200 || s.person.ID != want || s.person.Account("jellyfin") != map[string]string{"ana": "u-ana", "sam": "u-sam", "gran": "u-gran"}[want] {
			t.Errorf("%s = %d %s %q", peer, s.code, s.person.ID, s.person.Account("jellyfin"))
		}
	}
	if s := ask(t, g, "127.0.0.1:1", "100.64.1.1", map[string]string{headerLogin: "ana@github"}); s.person.Role != Admin {
		t.Error("Ana is not admin")
	}
	if s := ask(t, g, "127.0.0.1:1", "100.64.1.4", nil); s.device.Name != "Shared screen" || !s.device.Shared {
		t.Errorf("the kitchen Pi is not the shared screen: %+v", s.device)
	}
	// Nothing userless gets in unless it is mapped: not nas, not a TV added later.
	for _, peer := range []string{"100.64.1.5", "100.64.1.6"} {
		if s := ask(t, g, "127.0.0.1:1", peer, nil); s.code != 403 || !strings.Contains(s.body, "set up for Boldly") {
			t.Errorf("unmapped %s = %d %q", peer, s.code, s.body)
		}
	}
	if s := ask(t, g, "127.0.0.1:1", "", map[string]string{headerLogin: "lou@example.com"}); s.code != 403 {
		t.Error("Lou has no login yet, so nobody can be them")
	}

	// A developer's own Boldly on their laptop: the household is set up, but every request is them, from anywhere.
	h.As = "ana"
	if err := h.Check(); err != nil {
		t.Fatal(err)
	}
	for _, hdr := range []map[string]string{nil, {headerLogin: "sam@example.com"}} {
		s := ask(t, h.Gate(nil), "100.64.0.7:1", "", hdr)
		if s.code != 200 || s.person.ID != "ana" || s.person.Role != Admin || s.person.Account("jellyfin") != "u-ana" {
			t.Errorf("as ana = %+v", s)
		}
	}
	h.As = "nobody"
	if h.Check() == nil {
		t.Error("as someone not in the household")
	}
}
