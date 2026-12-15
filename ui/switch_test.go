package ui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// from asks through tailscale serve from the tailnet device at addr, which whois names.
func from(t *testing.T, srv *httptest.Server, addr, method, path string, form url.Values) (int, http.Header, string) {
	t.Helper()
	body := io.Reader(nil)
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, _ := http.NewRequest(method, srv.URL+path, body)
	req.Header.Set("X-Forwarded-For", addr)
	if login := (household.Whois.(tailnet))[addr].Login; login != "" {
		req.Header.Set("Tailscale-User-Login", login)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, string(b)
}

var codeRe = regexp.MustCompile(`data-code="(\d{6})"`)

// The kitchen screen is the kids' until someone switches it to themselves: it shows a code
// and a QR for it, they confirm on their own phone, and it is theirs until they switch it
// back (or it goes quiet).
func TestSwitchScreen(t *testing.T) {
	_, srv, _, _ := householdServer(t)

	// The screen says whose it is, and offers the switch.
	_, _, home := from(t, srv, kitchenAddr, "GET", "/notes", nil)
	mustContain(t, "screen", home, `class="who"`, ">Kids<", `href="/switch"`)

	code, _, page := from(t, srv, kitchenAddr, "GET", "/switch", nil)
	if code != 200 {
		t.Fatalf("switch page = %d", code)
	}
	mustContain(t, "switch page", page, "<svg", `class="qr"`, "/switch?code=", `hx-get="/switch/wait?code=`,
		"Scan with your phone", ">Not now<", "/switch</b>") // the address to type when there's no camera
	if !strings.Contains(page, "Kids&#39; screen") || strings.Contains(page, "Kids&#39;s") {
		t.Error("a name ending in s takes an apostrophe alone: Kids', not Kids's")
	}
	m := codeRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no code shown")
	}
	c := m[1]
	if _, h, _ := from(t, srv, kitchenAddr, "GET", "/switch/wait?code="+c, nil); h.Get("HX-Redirect") != "" {
		t.Error("the screen moved on before anyone confirmed")
	}

	// A shared screen can't confirm a code itself, nor can the TV.
	for _, addr := range []string{kitchenAddr, tvAddr} {
		if code, _, _ := from(t, srv, addr, "POST", "/switch/confirm", url.Values{"code": {c}}); code != http.StatusForbidden {
			t.Errorf("%s confirmed a switch: %d", addr, code)
		}
	}

	// Ana's phone opens the QR's address: it asks first, then switches.
	_, _, ask := from(t, srv, anaAddr, "GET", "/switch?code="+c, nil)
	mustContain(t, "confirm page", ask, "Kitchen screen", "Ana", `hx-post="/switch/confirm"`, `name="code" value="`+c+`"`, "10 minutes")
	_, _, done := from(t, srv, anaAddr, "POST", "/switch/confirm", url.Values{"code": {c}})
	mustContain(t, "confirmed", done, "Kitchen screen is yours", "Kids", `hx-post="/switch/back"`, `name="device" value="kitchen-pi"`)
	if _, h, _ := from(t, srv, kitchenAddr, "GET", "/switch/wait?code="+c, nil); h.Get("HX-Redirect") != "/" {
		t.Error("the screen didn't move on once confirmed")
	}
	_, _, home = from(t, srv, kitchenAddr, "GET", "/notes", nil)
	// Every page on the screen says it is borrowed, until when, and offers the way back.
	mustContain(t, "screen is Ana's", home, ">Ana<", `class="borrowed"`, "Ana&#39;s for now", "after 10 minutes quiet", "Switch back to Kids")

	// The code is used up, and says so.
	_, _, again := from(t, srv, anaAddr, "POST", "/switch/confirm", url.Values{"code": {c}})
	mustContain(t, "used code", again, "already used")

	// The screen, now Ana's, offers the way back, and takes it.
	_, _, page = from(t, srv, kitchenAddr, "GET", "/switch", nil)
	mustContain(t, "switched page", page, "Switch back to Kids", `hx-post="/switch/back"`)
	from(t, srv, kitchenAddr, "POST", "/switch/back", url.Values{})
	_, _, home = from(t, srv, kitchenAddr, "GET", "/notes", nil)
	mustContain(t, "back to the kids", home, ">Kids<")

	// On a phone of one's own, /switch takes a code typed in, and You leads there.
	_, _, own := from(t, srv, anaAddr, "GET", "/switch", nil)
	mustContain(t, "type a code", own, `inputmode="numeric"`, `autocomplete="one-time-code"`, `hx-post="/switch/confirm"`)
	_, _, you := from(t, srv, anaAddr, "GET", "/accounts", nil)
	mustContain(t, "you", you, `href="/switch"`, "Use a shared screen")

	// The phone that switched a screen can hand it back from where it is; nobody else can.
	code2, _, page2 := from(t, srv, kitchenAddr, "GET", "/switch", nil)
	c2 := codeRe.FindStringSubmatch(page2)
	if code2 != 200 || c2 == nil {
		t.Fatal("no second code")
	}
	from(t, srv, anaAddr, "POST", "/switch/confirm", url.Values{"code": {c2[1]}})
	from(t, srv, kitchenAddr, "GET", "/notes", nil)
	from(t, srv, tvAddr, "POST", "/switch/back", url.Values{"device": {"kitchen-pi"}})
	if _, _, h := from(t, srv, kitchenAddr, "GET", "/notes", nil); !strings.Contains(h, ">Ana<") {
		t.Error("the TV handed the screen back")
	}
	from(t, srv, anaAddr, "POST", "/switch/back", url.Values{"device": {"kitchen-pi"}})
	if _, _, h := from(t, srv, kitchenAddr, "GET", "/notes", nil); !strings.Contains(h, ">Kids<") {
		t.Error("Ana's phone didn't hand the screen back")
	}
}
