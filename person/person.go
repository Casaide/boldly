// Package person is who is asking: a Boldly person, their role, and the accounts they use in
// each source. Identity comes from the network in front of Boldly (Tailscale), never from a
// password Boldly keeps.
package person

import (
	"context"
	"slices"
)

// Role is what a person may do. Each verb names the least role that may call it. Everyone
// in the household is at least a member; there are no guests.
type Role string

const (
	Member Role = "member"
	Admin  Role = "admin"
)

var ranks = map[Role]int{Member: 1, Admin: 2}

// Valid reports whether r is a known role.
func (r Role) Valid() bool { return ranks[r] > 0 }

// Allows reports whether a person with role r may call a verb that needs min. An empty min
// is open to everyone.
func (r Role) Allows(min Role) bool { return min == "" || ranks[r] >= ranks[min] }

// Person is one member of the household as Boldly knows them.
type Person struct {
	// ID names the person in Boldly: their routines folder, their state. Lowercase letters,
	// digits and dashes.
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
	// Logins are the identities the network vouches for, e.g. a Tailscale login name.
	Logins []string `json:"logins"`
	// Accounts are the person's own account in a source, by source: {"jellyfin": "<user id>"},
	// so watched and favourites are theirs. A source without one uses its own default.
	Accounts map[string]string `json:"accounts,omitempty"`
	// Ask lets the person ask Claude to draft routines, where Ask is available.
	Ask bool `json:"ask,omitempty"`
	// Linked are the accounts the person linked themself, by source (see Links). Never in
	// config.json.
	Linked map[string]Link `json:"-"`
}

// Account is p's account in source: the one they linked, else the one configured, else "".
func (p Person) Account(source string) string {
	if l, ok := p.Linked[source]; ok {
		return l.ID
	}
	return p.Accounts[source]
}

// Has reports whether login is one of p's.
func (p Person) Has(login string) bool { return slices.Contains(p.Logins, login) }

type key struct{}

// With returns ctx carrying p.
func With(ctx context.Context, p Person) context.Context { return context.WithValue(ctx, key{}, p) }

// From returns the person ctx carries. A context without one is Boldly itself (a background
// refresh), which may do anything.
func From(ctx context.Context) (Person, bool) {
	p, ok := ctx.Value(key{}).(Person)
	return p, ok
}

// Allowed reports whether whoever ctx carries may call a verb that needs min.
func Allowed(ctx context.Context, min Role) bool {
	p, ok := From(ctx)
	return !ok || p.Role.Allows(min)
}

// Account is the account of whoever ctx carries in source, or "".
func Account(ctx context.Context, source string) string {
	p, _ := From(ctx)
	return p.Account(source)
}
