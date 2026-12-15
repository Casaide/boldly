package person

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Node is a tailnet device as Tailscale knows it.
type Node struct {
	Name  string   // its tailnet name: kitchen-pi
	Tags  []string // tag:screen; a tagged device has no user
	Login string   // its user's login, "" when tagged
}

// Whois names the tailnet device behind an address.
type Whois interface {
	Whois(ctx context.Context, ip string) (Node, error)
}

// ErrNoTailscale is a Whois that can't ask Tailscale at all, as opposed to an address
// Tailscale doesn't know.
var ErrNoTailscale = errors.New("tailscale can't be asked")

// LocalTailscale asks the tailscaled on this machine, through its local API socket.
type LocalTailscale struct {
	Socket string // default /var/run/tailscale/tailscaled.sock
}

func (t LocalTailscale) Whois(ctx context.Context, ip string) (Node, error) {
	if net.ParseIP(ip) == nil {
		return Node{}, fmt.Errorf("%q is not an address", ip)
	}
	sock := t.Socket
	if sock == "" {
		sock = "/var/run/tailscale/tailscaled.sock"
	}
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://local-tailscaled.sock/localapi/v0/whois?addr="+url.QueryEscape(ip), nil)
	res, err := c.Do(req)
	if err != nil {
		return Node{}, fmt.Errorf("%w: %v", ErrNoTailscale, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusForbidden:
		return Node{}, fmt.Errorf("%w: the local API refused Boldly's user", ErrNoTailscale)
	case res.StatusCode != http.StatusOK:
		return Node{}, fmt.Errorf("whois %s: %s", ip, res.Status)
	}
	var w struct {
		Node struct {
			Name         string
			ComputedName string
			Tags         []string
		}
		UserProfile struct{ LoginName string }
	}
	if err := json.NewDecoder(res.Body).Decode(&w); err != nil {
		return Node{}, fmt.Errorf("whois %s: %w", ip, err)
	}
	n := Node{Name: w.Node.ComputedName, Tags: w.Node.Tags}
	if n.Name == "" {
		n.Name, _, _ = strings.Cut(w.Node.Name, ".")
	}
	if len(n.Tags) == 0 {
		n.Login = w.UserProfile.LoginName
	}
	return n, nil
}

type deviceKey struct{}

// WithDevice returns ctx carrying the device that asked.
func WithDevice(ctx context.Context, d Device) context.Context {
	return context.WithValue(ctx, deviceKey{}, d)
}

// DeviceFrom is the device rule the request came under, if any.
func DeviceFrom(ctx context.Context) (Device, bool) {
	d, ok := ctx.Value(deviceKey{}).(Device)
	return d, ok
}

// ErrCode is a switch code that is unknown, used or out of time.
var ErrCode = errors.New("that code has run out: show a new one on the screen")

// ErrCodeUsed is a switch code already confirmed once.
var ErrCodeUsed = fmt.Errorf("that code was already used: %w", ErrCode)

const codeLife = time.Minute

// Switches hand a shared device to someone for a while. The screen shows a one-time code;
// the person confirms it on their own phone, where Boldly already knows them.
type Switches struct {
	h     Household
	mu    sync.Mutex
	codes map[string]*pending
	on    map[string]*switched // by device key
}

type pending struct {
	dev  Device
	at   time.Time
	used bool
}

type switched struct {
	dev         Device
	id          string
	since, last time.Time
}

// Code is a new one-time code for the shared device d to show.
func (s *Switches) Code(d Device) (string, error) {
	if !d.Shared || d.Key == "" {
		return "", fmt.Errorf("%s is not a shared device", d.Key)
	}
	now := s.h.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for c, p := range s.codes {
		if now.Sub(p.at) > 5*codeLife {
			delete(s.codes, c)
		}
	}
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return "", err
		}
		c := fmt.Sprintf("%06d", n.Int64())
		if s.codes[c] == nil {
			s.codes[c] = &pending{dev: d, at: now}
			return c, nil
		}
	}
}

// Confirm switches the device that showed code to p.
func (s *Switches) Confirm(code string, p Person) (Device, error) {
	now := s.h.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	pd := s.codes[strings.ReplaceAll(strings.TrimSpace(code), " ", "")]
	switch {
	case pd != nil && pd.used:
		return Device{}, ErrCodeUsed
	case pd == nil || now.Sub(pd.at) > codeLife:
		return Device{}, ErrCode
	}
	pd.used = true
	s.on[pd.dev.Key] = &switched{dev: pd.dev, id: p.ID, since: now, last: now}
	return pd.dev, nil
}

// CodeState is where a switch code is.
type CodeState int

const (
	CodeGone    CodeState = iota // unknown, out of time, or another device's
	CodeWaiting                  // shown, not yet confirmed
	CodeUsed                     // confirmed: the device is switched
)

// State is where code stands for the device d that showed it.
func (s *Switches) State(code string, d Device) CodeState {
	now := s.h.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	pd := s.codes[code]
	switch {
	case pd == nil || pd.dev.Key != d.Key:
		return CodeGone
	case pd.used:
		return CodeUsed
	case now.Sub(pd.at) > codeLife:
		return CodeGone
	}
	return CodeWaiting
}

// Pending is the device a live code was shown on, for the phone to name before confirming.
func (s *Switches) Pending(code string) (Device, bool) {
	now := s.h.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	pd := s.codes[strings.ReplaceAll(strings.TrimSpace(code), " ", "")]
	if pd == nil || pd.used || now.Sub(pd.at) > codeLife {
		return Device{}, false
	}
	return pd.dev, true
}

// Until is when d, switched, goes back at the latest, and the quiet spell that sends it
// back sooner.
func (s *Switches) Until(d Device) (latest time.Time, idle time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	on := s.on[d.Key]
	if on == nil {
		return time.Time{}, 0, false
	}
	return on.since.Add(s.h.duration(s.h.Max, time.Hour)), s.h.duration(s.h.Idle, 10*time.Minute), true
}

// Limits are the quiet spell and the longest a switched device stays switched.
func (s *Switches) Limits() (idle, max time.Duration) {
	return s.h.duration(s.h.Idle, 10*time.Minute), s.h.duration(s.h.Max, time.Hour)
}

// BackFor gives the device key back to its own person if p is who it is switched to: the
// phone that switched a screen hands it back from wherever it is.
func (s *Switches) BackFor(key string, p Person) (Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	on := s.on[key]
	if on == nil || on.id != p.ID {
		return Device{}, false
	}
	delete(s.on, key)
	return on.dev, true
}

// Back gives d back to its own person.
func (s *Switches) Back(d Device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.on, d.Key)
}

// current is who the device is switched to, keeping it so while in use.
func (s *Switches) current(key string) (string, bool) {
	now := s.h.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	on := s.on[key]
	if on == nil {
		return "", false
	}
	if now.Sub(on.last) > s.h.duration(s.h.Idle, 10*time.Minute) || now.Sub(on.since) > s.h.duration(s.h.Max, time.Hour) {
		delete(s.on, key)
		return "", false
	}
	on.last = now
	return on.id, true
}
