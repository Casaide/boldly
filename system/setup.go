package system

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"
)

// Setup is what one Boldly hands another so it needn't be set up by hand: the systems it reads
// and the routines it runs. It never holds a secret: no server key, no token, no password.
// Accounts are linked again where it is imported.
type Setup struct {
	Systems  []System
	Routines map[string]string // file name -> CUE source
}

// Imported says what an import took: the kinds of system, the routines added, and the routines
// left as they were because one of that name is here already.
type Imported struct {
	Systems  []string
	Routines []string
	Kept     []string
}

// MaxSetup is the most a setup may weigh.
const MaxSetup = 1 << 20

var routineFile = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.cue$`)

type wire struct {
	Systems map[string]struct {
		URL string `json:"url"`
	} `json:"systems,omitempty"`
	Routines map[string]string `json:"routines,omitempty"`
}

// Encode writes s as CUE.
func Encode(s Setup) ([]byte, error) {
	w := wire{Systems: map[string]struct {
		URL string `json:"url"`
	}{}, Routines: s.Routines}
	for _, sys := range s.Systems {
		w.Systems[sys.Kind] = struct {
			URL string `json:"url"`
		}{sys.URL}
	}
	v := cuecontext.New().Encode(w)
	if err := v.Err(); err != nil {
		return nil, err
	}
	b, err := format.Node(v.Syntax(cue.Concrete(true)))
	if err != nil {
		return nil, err
	}
	head := "// A Boldly setup: the systems it reads and the routines it runs. No secrets: link your\n// accounts again after importing it (Settings › Sources › Import a setup).\n"
	return append([]byte(head), b...), nil
}

// Decode reads a setup, refusing what Boldly couldn't keep: an address that isn't one, a
// routine file name that isn't a plain name.
func Decode(b []byte) (Setup, error) {
	if len(b) > MaxSetup {
		return Setup{}, fmt.Errorf("a setup is at most %d KB", MaxSetup>>10)
	}
	v := cuecontext.New().CompileBytes(b)
	if err := v.Err(); err != nil {
		return Setup{}, fmt.Errorf("not a Boldly setup: %w", err)
	}
	var w wire
	if err := v.Decode(&w); err != nil {
		return Setup{}, fmt.Errorf("not a Boldly setup: %w", err)
	}
	s := Setup{Routines: w.Routines}
	for kind, sys := range w.Systems {
		one := System{Kind: kind, URL: strings.TrimRight(sys.URL, "/")}
		if err := Check(one); err != nil {
			return Setup{}, err
		}
		s.Systems = append(s.Systems, one)
	}
	slices.SortFunc(s.Systems, func(a, b System) int { return strings.Compare(a.Kind, b.Kind) })
	for name := range s.Routines {
		if !routineFile.MatchString(name) {
			return Setup{}, fmt.Errorf("%q is not a routine file name", name)
		}
	}
	return s, nil
}

// From is s as pulled from the Boldly at addr: its loopback addresses are that Boldly's own host.
func (s Setup) From(addr string) Setup {
	at, err := url.Parse(addr)
	if err != nil || at.Hostname() == "" {
		return s
	}
	out := s
	out.Systems = slices.Clone(s.Systems)
	for i, sys := range out.Systems {
		u, err := url.Parse(sys.URL)
		if err != nil {
			continue
		}
		h := u.Hostname()
		if ip := net.ParseIP(h); h == "localhost" || (ip != nil && ip.IsLoopback()) {
			port := u.Port()
			u.Host = at.Hostname()
			if port != "" {
				u.Host = net.JoinHostPort(at.Hostname(), port)
			}
			out.Systems[i].URL = u.String()
		}
	}
	return out
}
