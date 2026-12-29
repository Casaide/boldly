package wasm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchChecksHash(t *testing.T) {
	src := pack(t, May{})
	body, _ := os.ReadFile(filepath.Join(src.Dir, "cat.wasm"))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad.wasm" {
			w.Write(append([]byte{}, body[:len(body)-1]...))
			w.Write([]byte{0})
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	old := http.DefaultClient
	http.DefaultClient = srv.Client()
	defer func() { http.DefaultClient = old }()

	p := *src
	p.Dir = t.TempDir()
	p.Download = map[string]string{"cat.wasm": srv.URL + "/cat.wasm"}
	p.Sizes = map[string]int64{"cat.wasm": int64(len(body))}
	if p.Here() || p.Missing() != int64(len(body)) {
		t.Fatal("should be missing")
	}
	var last int64
	if err := p.Fetch(context.Background(), func(d, _ int64) { last = d }); err != nil {
		t.Fatal(err)
	}
	if !p.Here() || last != int64(len(body)) {
		t.Fatalf("here %v, progress %d", p.Here(), last)
	}
	if err := p.Remove(); err != nil || p.Here() {
		t.Fatalf("remove: %v", err)
	}
	p.Download["cat.wasm"] = srv.URL + "/bad.wasm"
	if p.Fetch(context.Background(), nil) == nil || p.Here() {
		t.Fatal("kept a file that doesn't match its hash")
	}
	left, _ := filepath.Glob(filepath.Join(p.Dir, "*.part-*"))
	if len(left) > 0 {
		t.Fatalf("left %v", left)
	}
}
