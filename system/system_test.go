package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Systems added in Boldly are kept in its own data, as CUE a person can read: one per kind,
// replaced when added again, gone when removed.
func TestStore(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	if got, err := s.List(); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v %v", got, err)
	}
	if err := s.Put(System{Kind: "jellyfin", URL: "http://nas:8096"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(System{Kind: "netdata", URL: "http://nas:19999/"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(System{Kind: "jellyfin", URL: "https://media.example"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(s.Dir, File))
	if !strings.Contains(string(b), `jellyfin: url: "https://media.example"`) {
		t.Errorf("not CUE a person can read:\n%s", b)
	}
	got, err := s.List()
	if err != nil || len(got) != 2 || got[0] != (System{Kind: "jellyfin", URL: "https://media.example"}) || got[1].URL != "http://nas:19999" {
		t.Fatalf("list: %+v %v", got, err)
	}
	if err := s.Remove("jellyfin"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(); len(got) != 1 || got[0].Kind != "netdata" {
		t.Errorf("after remove: %+v", got)
	}
}

// An address is a web address with a host; a kind is a name.
func TestStoreRefuses(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for _, bad := range []System{
		{Kind: "jellyfin", URL: "nas:8096"},
		{Kind: "jellyfin", URL: "ftp://nas"},
		{Kind: "jellyfin", URL: "http://"},
		{Kind: "Jelly fin", URL: "http://nas"},
		{Kind: "jellyfin", URL: "http://nas\"\nx: 1"},
	} {
		if err := s.Put(bad); err == nil {
			t.Errorf("took %+v", bad)
		}
	}
}
