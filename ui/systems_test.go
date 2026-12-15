package ui

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/casaide/boldly/system"
)

type fakeSystems struct{ added []system.System }

func (f *fakeSystems) Kinds() []system.Kind {
	return []system.Kind{{ID: "netdata", Title: "Netdata", Example: "http://server:19999"}}
}
func (f *fakeSystems) Added() ([]system.System, error) { return f.added, nil }
func (f *fakeSystems) Add(s system.System) error {
	if err := system.Check(s); err != nil {
		return err
	}
	f.added = append(f.added, s)
	return nil
}
func (f *fakeSystems) Remove(kind string) error { f.added = nil; return nil }
func (f *fakeSystems) Export() ([]byte, error)  { return system.Encode(system.Setup{Systems: f.added}) }
func (f *fakeSystems) Import([]byte, string) (system.Imported, error) {
	return system.Imported{}, nil
}
func (f *fakeSystems) Pull(context.Context, string) (system.Imported, error) {
	return system.Imported{}, nil
}

// An address Boldly can't use is said beside the form, which keeps what was typed; a post
// that isn't htmx's is refused, like every act.
func TestAddSystemRefused(t *testing.T) {
	srv, _ := setup(t, false, Options{Systems: &fakeSystems{}})
	form := url.Values{"kind": {"netdata"}, "url": {"nas:19999"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/settings/sources", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("a plain form post: %d", res.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/settings/sources", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	buf := make([]byte, 1<<16)
	for {
		n, err := res.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	res.Body.Close()
	mustContain(t, "refused", b.String(), "is not a web address", `value="nas:19999"`, "Add a system")
}
