package ui

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/person"
)

// accountsID is the Accounts place: the person's own accounts in the sources that have them.
const accountsID = "accounts"

// AccountsBay is the Accounts place: every account a person can link, or one's login form.
type AccountsBay struct {
	Rows   []AccountRow
	Form   *LinkForm
	Switch bool // offer to use a shared screen as this person
}

// AccountRow is one source a person can link an account in.
type AccountRow struct {
	Source, Title string
	As            string // the linked account's name; "" when not linked
	Linked        bool
}

// LinkForm is the login form for one source. It never carries a password back.
type LinkForm struct {
	Source, Title, Username, Error string
}

// accounts lays out the Accounts place for the person asking.
func (u *UI) accounts(ctx context.Context, set *routine.Set, loc Location, form *LinkForm, flash string) (Page, int) {
	p := u.frame(ctx, set, loc, "Accounts")
	p.Flash = flash
	who, _ := person.From(ctx)
	_, onDevice := person.DeviceFrom(ctx)
	bay := &AccountsBay{Switch: u.opts.Switches != nil && !onDevice}
	accs := u.host.Catalog().Accounts()
	for src, a := range accs {
		row := AccountRow{Source: src, Title: a.Title}
		if l, ok := who.Linked[src]; ok {
			row.Linked, row.As = true, l.Name
		}
		bay.Rows = append(bay.Rows, row)
	}
	sort.Slice(bay.Rows, func(i, j int) bool { return bay.Rows[i].Title < bay.Rows[j].Title })
	if loc.Button != "" {
		a, ok := accs[loc.Button]
		if !ok {
			p.Bay.Problems = []Problem{{Summary: "There is no account to link there."}}
			return p, http.StatusNotFound
		}
		if form == nil {
			form = &LinkForm{}
		}
		form.Source, form.Title = loc.Button, a.Title
		bay.Form = form
		p.Chain = append(p.Chain, Crumb{"Link " + a.Title, "/accounts/" + loc.Button})
	}
	p.Bay.Title, p.Bay.Accounts = "Accounts", bay
	return p, http.StatusOK
}

// link handles the login form and unlinking. Only htmx posts are taken, like every act.
func (u *UI) link(w http.ResponseWriter, r *http.Request, rest string) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "linking needs an htmx request", http.StatusForbidden)
		return
	}
	src, action, _ := strings.Cut(rest, "/")
	if _, ok := u.host.Catalog().Accounts()[src]; !ok || (action != "" && action != "unlink") || u.opts.Links == nil {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	who, _ := person.From(ctx)
	loc := Location{Routine: accountsID, Audio: -1, Sub: -1}
	if action == "unlink" {
		if err := u.opts.Links.Set(who.ID, src, person.Link{}); err != nil {
			log.Printf("ui: unlink %s: %v", src, err)
			http.Error(w, "could not unlink", http.StatusInternalServerError)
			return
		}
		delete(who.Linked, src)
		u.renderAccounts(w, r, person.With(ctx, who), loc, nil, "Unlinked.")
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	username := strings.TrimSpace(r.PostForm.Get("username"))
	password := r.PostForm.Get("password")
	r.PostForm.Del("password")
	r.Form.Del("password")
	l, err := u.host.Link(ctx, src, username, password)
	password = ""
	_ = password
	if err != nil {
		form := &LinkForm{Username: username, Error: "That username and password weren't accepted."}
		if !errors.Is(err, person.ErrLogin) {
			form.Error = "Linking didn't work just now. Try again in a moment."
			log.Printf("ui: link %s for %s: %v", src, who.ID, err)
		}
		loc.Button = src
		u.renderAccounts(w, r, ctx, loc, form, "")
		return
	}
	if err := u.opts.Links.Set(who.ID, src, l); err != nil {
		log.Printf("ui: keep link %s: %v", src, err)
		http.Error(w, "could not keep the link", http.StatusInternalServerError)
		return
	}
	if who.Linked == nil {
		who.Linked = map[string]person.Link{}
	}
	who.Linked[src] = l
	u.renderAccounts(w, r, person.With(ctx, who), loc, nil, "Linked.")
}

func (u *UI) renderAccounts(w http.ResponseWriter, r *http.Request, ctx context.Context, loc Location, form *LinkForm, flash string) {
	set, _ := u.routines(ctx)
	p, status := u.accounts(ctx, set, loc, form, flash)
	w.Header().Set("HX-Push-Url", loc.URL())
	u.render(w, r.WithContext(ctx), p, status)
}

// relinkProblem is a read refused because a linked account's token no longer works.
func (u *UI) relinkProblem(verb string, err error) (Problem, bool) {
	src := strings.ToLower(u.host.Source(verb))
	title := u.host.Source(verb)
	switch {
	case errors.Is(err, person.ErrRelink):
		return Problem{Summary: "Your " + title + " account needs linking again.", Detail: err.Error(),
			Link: &Crumb{"Link again", "/accounts/" + src}}, true
	case errors.Is(err, person.ErrNotLinked):
		return Problem{Summary: title + " works as your own account: link it to use it here.", Detail: err.Error(),
			Link: &Crumb{"Link your account", "/accounts/" + src}, Calm: true}, true
	}
	return Problem{}, false
}
