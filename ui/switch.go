package ui

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/casaide/boldly/person"
)

// switchID is the place where a shared screen is switched to someone, and where a phone
// confirms it.
const switchID = "switch"

// SwitchBay is the switch place, in one of its modes:
//
//	show      the shared screen shows a code, as digits and a QR, until a phone confirms it
//	switched  the shared screen is someone's for now, and offers to switch back
//	confirm   a phone asks its person before switching the screen to them
//	enter     a phone takes a code typed in
//	done      a phone has switched the screen
//	returned  a phone has handed the screen back
//	off       there is nothing here to switch
type SwitchBay struct {
	Mode   string
	Device string // the shared screen's name
	Owner  string // whose it is when not switched
	Who    string // who it is now, or who is confirming
	Code   string
	Key    string        // the shared screen's tailnet name, for the phone to hand it back
	Link   string        // the address the QR holds
	Typed  string        // the address to type on a phone with no camera: host/switch
	QR     template.HTML // an SVG
	Until  string        // the latest it goes back, "13:20"
	Idle   string        // the quiet spell that sends it back sooner, "10 minutes"
	Error  string
	Reason string // why there is nothing to switch, when off
}

// switchPlace serves /switch and below.
func (u *UI) switchPlace(w http.ResponseWriter, r *http.Request, rest string) {
	ctx := r.Context()
	who, _ := person.From(ctx)
	dev, onDevice := person.DeviceFrom(ctx)
	sw := u.opts.Switches
	post := r.Method == http.MethodPost
	if post && r.Header.Get("HX-Request") != "true" {
		http.Error(w, "switching needs an htmx request", http.StatusForbidden)
		return
	}
	bay := &SwitchBay{}
	status := http.StatusOK
	switch {
	case sw == nil || who.ID == person.Owner.ID:
		bay.Mode, bay.Reason = "off", "This Boldly serves one person, so there is nobody to switch to."
	case rest == "wait" && !post:
		u.switchWait(w, r, dev)
		return
	case rest == "back" && post && onDevice:
		if dev.Shared {
			sw.Back(dev)
		}
		w.Header().Set("HX-Redirect", "/")
		return
	case rest == "back" && post:
		d, ok := sw.BackFor(r.PostFormValue("device"), who)
		if !ok {
			bay.Mode, bay.Reason = "off", "That screen isn't yours now, so there is nothing to hand back."
			break
		}
		bay.Mode, bay.Device, bay.Owner = "returned", d.Name, u.personName(d.Person)
	case rest == "confirm" && post:
		if onDevice {
			// A screen can't hand itself, or another screen, to anyone: only a phone of
			// one's own, which Tailscale knows as its person's, confirms.
			bay.Mode, bay.Error = "enter", "Confirm on your own phone, not on a shared screen."
			status = http.StatusForbidden
			break
		}
		d, err := sw.Confirm(r.PostFormValue("code"), who)
		switch {
		case errors.Is(err, person.ErrCodeUsed):
			bay.Mode, bay.Error = "enter", "That code was already used. On the shared screen, press the name in the corner for a new one."
		case errors.Is(err, person.ErrCode):
			bay.Mode, bay.Error = "enter", "That code has run out. On the shared screen, press the name in the corner for a new one."
		case err != nil:
			bay.Mode, bay.Error = "enter", err.Error()
		}
		if err != nil {
			break
		}
		bay.Mode, bay.Device, bay.Who, bay.Key = "done", d.Name, who.Name, d.Key
		bay.Owner = u.personName(d.Person)
		u.switchTimes(bay, sw, d)
	case rest != "":
		http.NotFound(w, r)
		return
	case onDevice && dev.Shared && dev.Switched:
		bay.Mode, bay.Device, bay.Who, bay.Owner = "switched", dev.Name, who.Name, u.personName(dev.Person)
		u.switchTimes(bay, sw, dev)
	case onDevice && dev.Shared:
		code, err := sw.Code(dev)
		if err != nil {
			bay.Mode, bay.Reason = "off", err.Error()
			break
		}
		bay.Mode, bay.Device, bay.Who, bay.Code = "show", dev.Name, who.Name, code
		bay.Link = origin(r) + "/switch?code=" + code
		bay.Typed = r.Host + "/switch"
		bay.QR = qrSVG(bay.Link)
	case onDevice:
		bay.Mode, bay.Reason = "off", dev.Name+" is always "+possessive(u.personName(dev.Person))+"; it can't be switched."
	case r.URL.Query().Get("code") != "":
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		d, ok := sw.Pending(code)
		if !ok {
			bay.Mode, bay.Error = "enter", "That code has run out. Show a new one on the screen and try again."
			break
		}
		bay.Mode, bay.Device, bay.Who, bay.Code = "confirm", d.Name, who.Name, code
		bay.Owner = u.personName(d.Person)
		idle, max := sw.Limits()
		bay.Idle, bay.Until = humanMinutes(idle), "after "+humanMinutes(max)+" at most"
	default:
		bay.Mode, bay.Who = "enter", who.Name
	}
	set, _ := u.routines(ctx)
	p := u.frame(ctx, set, Location{Routine: switchID, Audio: -1, Sub: -1}, "Whose screen")
	p.Bay.Title, p.Bay.Switch = "Whose screen", bay
	u.render(w, r, p, status)
}

// switchWait answers the shared screen's poll: nothing yet, done (go home as the new
// person), or the code ran out (show a new one).
func (u *UI) switchWait(w http.ResponseWriter, r *http.Request, dev person.Device) {
	switch u.opts.Switches.State(r.URL.Query().Get("code"), dev) {
	case person.CodeWaiting:
		w.WriteHeader(http.StatusNoContent)
	case person.CodeUsed:
		w.Header().Set("HX-Redirect", "/")
	default:
		w.Header().Set("HX-Redirect", "/switch")
	}
}

func (u *UI) switchTimes(bay *SwitchBay, sw *person.Switches, d person.Device) {
	if latest, idle, ok := sw.Until(d); ok {
		bay.Until = "at " + latest.In(time.Local).Format("15:04") + " at the latest"
		bay.Idle = humanMinutes(idle)
	}
}

// Borrowed is a shared screen switched to someone, as every page on it says.
type Borrowed struct {
	Who, Owner, Until, Idle string
}

// borrowed is what the shared screen asking is switched to, if it is.
func (u *UI) borrowed(ctx context.Context) *Borrowed {
	who, _ := person.From(ctx)
	d, ok := person.DeviceFrom(ctx)
	if !ok || !d.Switched || u.opts.Switches == nil {
		return nil
	}
	b := &Borrowed{Who: who.Name, Owner: u.personName(d.Person)}
	if latest, idle, ok := u.opts.Switches.Until(d); ok {
		b.Until, b.Idle = latest.In(time.Local).Format("15:04"), humanMinutes(idle)
	}
	return b
}

// personName is the household name of id, or id.
func (u *UI) personName(id string) string {
	if u.opts.People != nil {
		if p, ok := u.opts.People(id); ok {
			return p.Name
		}
	}
	return id
}

func humanMinutes(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m == 1 {
		return "a minute"
	}
	if m%60 == 0 && m >= 60 {
		if m == 60 {
			return "an hour"
		}
		return fmt.Sprintf("%d hours", m/60)
	}
	return fmt.Sprintf("%d minutes", m)
}

// origin is the scheme and host the request came in on, as the phone must open it.
func origin(r *http.Request) string {
	host := r.Host
	scheme := r.Header.Get("X-Forwarded-Proto")
	if scheme != "https" && scheme != "http" {
		scheme = "http"
		name, _, err := net.SplitHostPort(host)
		if err != nil {
			name = host
		}
		if r.TLS != nil || strings.HasSuffix(name, ".ts.net") {
			scheme = "https"
		}
	}
	return scheme + "://" + host
}

// qrSVG draws text as a QR code: dark modules on a white field with the quiet zone, as
// cameras expect whatever the skin.
func qrSVG(text string) template.HTML {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	const quiet = 4
	n := c.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="qr" viewBox="0 0 %d %d" role="img" aria-label="QR code for %s" shape-rendering="crispEdges" xmlns="http://www.w3.org/2000/svg"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, template.HTMLEscapeString(text), n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String())
}
