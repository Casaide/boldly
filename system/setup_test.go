package system

import (
	"strings"
	"testing"
)

// A setup is what one Boldly hands another: its systems and routines, as CUE, and never a
// secret (accounts are linked again where it is imported).
func TestSetupRoundTrip(t *testing.T) {
	in := Setup{
		Systems:  []System{{Kind: "jellyfin", URL: "https://nas.example.ts.net:8096"}, {Kind: "netdata", URL: "http://127.0.0.1:19999"}},
		Routines: map[string]string{"watch.cue": "// Watch list\nname: \"watch\"\ntitle: \"Watch \\\"list\\\"\"\n"},
	}
	b, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "jellyfin:") || !strings.HasPrefix(string(b), "//") {
		t.Errorf("not a readable CUE setup:\n%s", b)
	}
	out, err := Decode(b)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if len(out.Systems) != 2 || out.Systems[0] != in.Systems[0] || out.Routines["watch.cue"] != in.Routines["watch.cue"] {
		t.Errorf("round trip: %+v", out)
	}
}

func TestSetupRefuses(t *testing.T) {
	for _, bad := range []string{
		`systems: jellyfin: url: "nas"`,
		`routines: "../evil.cue": "x"`,
		`routines: "people/ana/x.cue": "x"`,
		`not cue at all {`,
	} {
		if _, err := Decode([]byte(bad)); err == nil {
			t.Errorf("took %s", bad)
		}
	}
}

// A setup pulled from another Boldly names that Boldly's own loopback addresses: seen from here
// they are that Boldly's host.
func TestSetupFrom(t *testing.T) {
	s := Setup{Systems: []System{{Kind: "netdata", URL: "http://127.0.0.1:19999"}, {Kind: "jellyfin", URL: "http://localhost:8096/jf"}, {Kind: "silverbullet", URL: "https://notes.example"}}}
	s = s.From("https://nas.tail.ts.net/settings/setup.cue")
	want := []string{"http://nas.tail.ts.net:19999", "http://nas.tail.ts.net:8096/jf", "https://notes.example"}
	for i, sys := range s.Systems {
		if sys.URL != want[i] {
			t.Errorf("%s: %s, want %s", sys.Kind, sys.URL, want[i])
		}
	}
}
