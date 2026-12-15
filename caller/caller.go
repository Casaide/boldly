// Package caller is who an action runs for, as the host says. Boldly passes the caller to
// plugins that ask for it and keeps each caller's answers apart; who people are, how they
// sign in and what their roles allow is the host's to decide (see adapter.Host.Allow).
package caller

import (
	"context"
	"errors"
)

// Caller is who an action runs for.
type Caller struct {
	// ID names the caller to the host: whose answers, notices and accounts these are.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Role is the host's word for what the caller may do. Boldly passes it on and asks the
	// host about it; it gives it no meaning of its own.
	Role string `json:"role,omitempty"`
	// Accounts are the caller's own account in a source, by source: {"jellyfin": "<user id>"}.
	Accounts map[string]string `json:"accounts,omitempty"`
	// Linked are the accounts the caller linked themself, by source, with the token that acts
	// as them. Secret: never written out.
	Linked map[string]Link `json:"-"`
}

// DefaultID is the caller of a context that carries none: the host's one owner.
const DefaultID = "owner"

// Account is c's account in source: the one they linked, else the one configured, else "".
func (c Caller) Account(source string) string {
	if l, ok := c.Linked[source]; ok {
		return l.ID
	}
	return c.Accounts[source]
}

// Link is a caller's own account in a source, linked by them: who they are there, and the
// token that acts as them. The password it was traded for is never kept.
type Link struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Token string `json:"token"`
}

// ErrRelink is a linked account the source no longer accepts: the caller links it again.
var ErrRelink = errors.New("the linked account was refused: link it again")

// ErrNotLinked is a source that works only as the caller's own account, which they haven't
// linked yet.
var ErrNotLinked = errors.New("link your account first")

// ErrLogin is a username and password the source does not accept.
var ErrLogin = errors.New("that username and password were not accepted")

type key struct{}

// With returns ctx carrying c.
func With(ctx context.Context, c Caller) context.Context { return context.WithValue(ctx, key{}, c) }

// From returns the caller ctx carries. A context without one is the host itself (a
// background refresh).
func From(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(key{}).(Caller)
	return c, ok
}

// ID is the id of whoever ctx carries, or DefaultID.
func ID(ctx context.Context) string {
	if c, ok := From(ctx); ok {
		return c.ID
	}
	return DefaultID
}

// Account is the account of whoever ctx carries in source, or "".
func Account(ctx context.Context, source string) string {
	c, _ := From(ctx)
	return c.Account(source)
}

// Token is the token of whoever ctx carries in source, if they linked one.
func Token(ctx context.Context, source string) string {
	c, _ := From(ctx)
	return c.Linked[source].Token
}
