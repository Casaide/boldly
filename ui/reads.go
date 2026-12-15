package ui

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/casaide/subroutine/routine"
)

// readsFor is how long the composer reuses what a source read: pressing keys doesn't scan the
// radio or ask a server again each time. Run reads afresh, and what it reads is kept.
const readsFor = time.Minute

// reads are the composer's recent answers from sources, by person, verb and params. Boldly's
// own parts (lists, numbers, time, chance) are never kept: they are quick, and time and
// chance must not stand still.
type reads struct {
	mu  sync.Mutex
	got map[string]readAnswer
}

type readAnswer struct {
	v  any
	at time.Time
}

func readKey(who, verb string, params map[string]any) string {
	b, _ := json.Marshal(params)
	return who + "\x00" + verb + "\x00" + string(b)
}

// readKept is a source's answer to verb, when the composer may reuse one.
func (u *UI) readKept(ctx context.Context, verb string, params map[string]any) (any, bool) {
	if !u.keepable(verb) {
		return nil, false
	}
	u.reads.mu.Lock()
	defer u.reads.mu.Unlock()
	a, ok := u.reads.got[readKey(whoID(ctx), verb, params)]
	if !ok || time.Since(a.at) > readsFor {
		return nil, false
	}
	return a.v, true
}

// readKeep remembers a source's answer to verb for the composer.
func (u *UI) readKeep(ctx context.Context, verb string, params map[string]any, v any) {
	if !u.keepable(verb) {
		return
	}
	u.reads.mu.Lock()
	defer u.reads.mu.Unlock()
	if u.reads.got == nil {
		u.reads.got = map[string]readAnswer{}
	}
	now := time.Now()
	for k, a := range u.reads.got { // old ones go as new ones come
		if now.Sub(a.at) > readsFor {
			delete(u.reads.got, k)
		}
	}
	u.reads.got[readKey(whoID(ctx), verb, params)] = readAnswer{v, now}
}

// readForget drops what the composer kept for this person: an act may have changed it.
func (u *UI) readForget(ctx context.Context) {
	u.reads.mu.Lock()
	defer u.reads.mu.Unlock()
	pre := whoID(ctx) + "\x00"
	for k := range u.reads.got {
		if strings.HasPrefix(k, pre) {
			delete(u.reads.got, k)
		}
	}
}

// keepable: a read from a source, not one of Boldly's own parts.
func (u *UI) keepable(verb string) bool {
	cat := u.host.Catalog()
	if vb, ok := cat.Verb(verb); !ok || vb.Tier != "read" {
		return false
	}
	for _, a := range cat.Adapters() {
		for _, v := range a.Verbs {
			if v == verb {
				return !a.Own
			}
		}
	}
	return false
}

// keepingCaller runs a real Run through the host and keeps what its reads gave, so the
// composer then shows them without reading again.
type keepingCaller struct{ u *UI }

func (k keepingCaller) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	v, err := k.u.host.Call(ctx, verb, params)
	if err == nil {
		k.u.readKeep(ctx, verb, params, v)
	}
	return v, err
}

var _ routine.Caller = keepingCaller{}
