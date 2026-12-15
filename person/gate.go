package person

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The headers tailscale serve sets on what it proxies, naming the tailnet user. Tagged
// devices (a TV logged in as a device, not a person) come without them.
const (
	headerLogin = "Tailscale-User-Login"
	headerName  = "Tailscale-User-Name"
)

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Household is everyone Boldly serves.
type Household struct {
	People []Person `json:"people"`
	// Devices say which person a tailnet device is, whoever it is logged in as: a shared
	// screen in the kitchen, the TV. A device without a user (tagged) and without a rule is
	// turned away.
	Devices []Device `json:"devices,omitempty"`
	// Idle and Max bound a shared device switched to someone: it goes back to its own person
	// after Idle without use, or Max at the most. Go durations; 10m and 1h by default.
	Idle string `json:"idle,omitempty"`
	Max  string `json:"max,omitempty"`
	// As makes Boldly serve only this person, whoever reaches it and from wherever: someone's
	// own Boldly (a developer's Mac) while the household is set up for the shared one. Set by
	// the -as flag, never in config.json.
	As string `json:"-"`
	// Whois names the tailnet device behind an address; nil leaves only the user headers.
	Whois Whois `json:"-"`
	// Now is the clock; nil means time.Now.
	Now func() time.Time `json:"-"`
	// Links are the accounts people linked themselves, loaded into each request's person.
	Links *Links `json:"-"`
}

// Device is a rule for one tailnet device or a tag of them, and, on a request, the device
// that asked.
type Device struct {
	// Match is the device's tailnet name (kitchen-pi), or a tag (tag:screen).
	Match string `json:"match"`
	// Name is what the household calls it: "Kitchen screen".
	Name string `json:"name"`
	// Person is who it is, unless switched.
	Person string `json:"person"`
	// Shared lets anyone in the household switch it to themselves for a while, from their
	// own phone.
	Shared bool `json:"shared,omitempty"`

	Key      string `json:"-"` // on a request: the tailnet name of the device that asked
	Switched bool   `json:"-"` // on a request: someone switched it to themselves
}

func (d Device) matches(n Node) bool {
	return d.Match == n.Name || slices.Contains(n.Tags, d.Match)
}

// Check says what is wrong with h, if anything.
func (h Household) Check() error {
	seen := map[string]bool{}
	logins := map[string]bool{}
	for _, p := range h.People {
		if !validID.MatchString(p.ID) {
			return fmt.Errorf("people: bad id %q", p.ID)
		}
		if seen[p.ID] {
			return fmt.Errorf("people: %s twice", p.ID)
		}
		seen[p.ID] = true
		if !p.Role.Valid() {
			return fmt.Errorf("people: %s: role %q is not member or admin", p.ID, p.Role)
		}
		for _, l := range p.Logins {
			if logins[l] {
				return fmt.Errorf("people: login %s belongs to two people", l)
			}
			logins[l] = true
		}
	}
	for _, d := range h.Devices {
		if d.Match == "" {
			return fmt.Errorf("people: a device rule matches nothing")
		}
		if !seen[d.Person] {
			return fmt.Errorf("people: device %s: %q is not one of the people", d.Match, d.Person)
		}
	}
	for name, v := range map[string]string{"idle": h.Idle, "max": h.Max} {
		if v != "" {
			if d, err := time.ParseDuration(v); err != nil || d <= 0 {
				return fmt.Errorf("people: %s %q is not a duration like 10m", name, v)
			}
		}
	}
	if h.As != "" && !seen[h.As] {
		return fmt.Errorf("people: -as %q is not one of the people", h.As)
	}
	return nil
}

// Person is the household member with that id.
func (h Household) Person(id string) (Person, bool) {
	for _, p := range h.People {
		if p.ID == id {
			return p, true
		}
	}
	return Person{}, false
}

func (h Household) byLogin(login string) (Person, bool) {
	for _, p := range h.People {
		if p.Has(login) {
			return p, true
		}
	}
	return Person{}, false
}

func (h Household) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h Household) duration(v string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	return def
}

// Owner is the one person of a Boldly with no household configured: whoever reaches it.
var Owner = Person{ID: "owner", Name: "Owner", Role: Admin}

// Gate puts the person asking, and the device they ask from, into each request's context,
// or turns the request away.
type Gate struct {
	h    Household
	next http.Handler
	sw   *Switches
}

// Gate is the gate in front of next.
//
// With no people configured, everyone is Owner: a Boldly for one, on a trusted network.
// With people, Boldly sits behind tailscale serve on localhost, and a request is trusted only
// when it comes from the loopback address. Then a device rule for the tailnet device that
// asked names the person; else its Tailscale user does. A device with neither, and anything
// that reaches Boldly another way (above all one carrying headers it could have forged), is
// turned away.
func (h Household) Gate(next http.Handler) *Gate {
	return &Gate{h: h, next: next, sw: &Switches{h: h, codes: map[string]*pending{}, on: map[string]*switched{}}}
}

// Switches are the gate's shared devices switched to someone.
func (g *Gate) Switches() *Switches { return g.sw }

// refusal is a calm page for someone or something Boldly doesn't serve.
type refusal struct {
	Title, Text, Name string // Name is the device's, to pass on
	log               string
}

func (r refusal) Error() string { return r.log }

var refusalPage = template.Must(template.New("").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Boldly</title><style>body{font:1.1rem/1.5 system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1.25rem;color:#ddd;background:#111}h1{font-size:1.4rem;font-weight:600}</style></head><body><h1>{{.Title}}</h1><p>{{.Text}}</p>{{with .Name}}<p>Its name:</p><p><code style="font-size:1.5rem;user-select:all">{{.}}</code></p>{{end}}</body></html>`))

func (g *Gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, d, err := g.identify(r)
	if err != nil {
		log.Printf("person: %s %s: %v", r.RemoteAddr, r.URL.Path, err)
		var ref refusal
		if !errors.As(err, &ref) {
			ref = refusal{Title: "Boldly can't tell who you are.", Text: "Open Boldly through the household's own address."}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		refusalPage.Execute(w, ref)
		return
	}
	if g.h.Links != nil {
		linked, err := g.h.Links.Of(p.ID)
		if err != nil {
			log.Printf("person: %v", err)
		}
		p.Linked = linked
	}
	ctx := With(r.Context(), p)
	if d.Key != "" {
		ctx = WithDevice(ctx, d)
	}
	g.next.ServeHTTP(w, r.WithContext(ctx))
}

func (g *Gate) identify(r *http.Request) (Person, Device, error) {
	h := g.h
	if len(h.People) == 0 {
		return Owner, Device{}, nil
	}
	if h.As != "" {
		p, _ := h.Person(h.As)
		return p, Device{}, nil
	}
	login := strings.TrimSpace(r.Header.Get(headerLogin))
	if !loopback(r.RemoteAddr) {
		if login != "" || r.Header.Get(headerName) != "" {
			return Person{}, Device{}, fmt.Errorf("Tailscale headers on a request that did not come through tailscale serve")
		}
		return Person{}, Device{}, fmt.Errorf("reach Boldly through tailscale serve")
	}
	if peer := lastHop(r.Header.Get("X-Forwarded-For")); peer != "" && h.Whois != nil {
		n, err := h.Whois.Whois(r.Context(), peer)
		switch {
		case errors.Is(err, ErrNoTailscale):
			log.Printf("person: %v; going by the user headers alone", err)
		case err != nil:
			return Person{}, Device{}, refusal{"This device isn't one of the household's.", "Ask whoever looks after Boldly to add it.", "", fmt.Sprintf("whois %s: %v", peer, err)}
		default:
			for _, d := range h.Devices {
				if !d.matches(n) {
					continue
				}
				d.Key = n.Name
				id := d.Person
				if on, ok := g.sw.current(d.Key); ok && d.Shared {
					id, d.Switched = on, true
				}
				p, _ := h.Person(id)
				return p, d, nil
			}
			if login == "" && len(n.Tags) == 0 {
				login = n.Login
			}
			if login == "" {
				return Person{}, Device{}, refusal{"This device isn't set up for Boldly.", "Ask whoever looks after Boldly to add it. They'll need its name.", n.Name, "unmapped device " + n.Name}
			}
		}
	}
	if login == "" {
		return Person{}, Device{}, refusal{"This device isn't set up for Boldly.", "Ask whoever looks after Boldly to add it.", "", "a device without a user, and no rule for it"}
	}
	if p, ok := h.byLogin(login); ok {
		return p, Device{}, nil
	}
	return Person{}, Device{}, refusal{"You're not one of this household's people yet.", "Ask whoever looks after Boldly to add you.", "", login + " is not one of this household"}
}

// lastHop is the address tailscale serve added to X-Forwarded-For: the one before it may
// be anything the client sent.
func lastHop(xff string) string {
	if i := strings.LastIndex(xff, ","); i >= 0 {
		xff = xff[i+1:]
	}
	return strings.TrimSpace(xff)
}

func loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
