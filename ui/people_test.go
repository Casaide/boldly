package ui

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/casaide/subroutine/std"

	"github.com/casaide/boldly/demo"
	"github.com/casaide/boldly/plugin"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/person"
)

// links is the private link store of the latest householdServer.
var links *person.Links

var household = person.Household{
	People: []person.Person{
		{ID: "ana", Name: "Ana", Role: person.Admin, Logins: []string{"ana@example.com"}},
		{ID: "kids", Name: "Kids", Role: person.Member, Logins: []string{"kids@example.com"}},
		{ID: "tv", Name: "Living room", Role: person.Member},
	},
	Devices: []person.Device{
		{Match: "tag:tv", Name: "Living room TV", Person: "tv"},
		{Match: "kitchen-pi", Name: "Kitchen screen", Person: "kids", Shared: true},
	},
	Whois: tailnet{
		tvAddr:      {Name: "lounge-tv", Tags: []string{"tag:tv"}},
		kitchenAddr: {Name: "kitchen-pi", Login: "ana@example.com"}, // Ana's Pi, the kitchen screen
		anaAddr:     {Name: "ana-phone", Login: "ana@example.com"},
	},
}

// tvAddr is the TV's tailnet address: a device without a user, set up as the household's.
const (
	tvAddr      = "100.64.0.4"
	kitchenAddr = "100.64.0.3"
	anaAddr     = "100.64.0.1"
)

// tailnet fakes Tailscale's whois.
type tailnet map[string]person.Node

func (t tailnet) Whois(_ context.Context, ip string) (person.Node, error) {
	if n, ok := t[ip]; ok {
		return n, nil
	}
	return person.Node{}, fmt.Errorf("%s is not on the tailnet", ip)
}

// householdServer serves the demo to the household above, behind the Tailscale gate.
func householdServer(t *testing.T) (http.Handler, *httptest.Server, *demo.Demo, string) {
	t.Helper()
	d := demo.New()
	runner := &plugin.Runner{Funcs: d.Plugins()}
	for name, fn := range std.Plugins() {
		runner.Funcs[name] = fn
	}
	host, err := adapter.New(context.Background(), runner)
	if err != nil {
		t.Fatal(err)
	}
	host.Refresh(context.Background())
	dir := t.TempDir()
	hh := household
	hh.Links = &person.Links{Path: filepath.Join(t.TempDir(), "private", "links.json")}
	links = hh.Links
	mux := http.NewServeMux()
	h := hh.Gate(mux)
	u, err := New(host, Options{Routines: []string{dir}, Links: hh.Links, Switches: h.Switches(), People: hh.Person})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/", u)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return h, srv, d, dir
}

func as(t *testing.T, srv *httptest.Server, login, method, path string, form url.Values) (int, string) {
	t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req, _ := http.NewRequest(method, srv.URL+path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("HX-Request", "true")
	}
	if login != "" {
		req.Header.Set("Tailscale-User-Login", login)
	} else {
		req.Header.Set("X-Forwarded-For", tvAddr) // the TV, through tailscale serve
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var b strings.Builder
	buf := make([]byte, 32<<10)
	for {
		n, err := res.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return res.StatusCode, b.String()
}
