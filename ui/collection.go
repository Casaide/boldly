package ui

import (
	"cmp"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/person"
)

// collectionPath is New collection in Routines: a collection made in one go.
const collectionPath = deeperID + "/collection"

// CollectionBay is the New collection form: a name, what it holds and where it is kept,
// each a row of choices, with what was chosen kept when something is missing.
type CollectionBay struct {
	Title string
	Kinds []Option
	Keeps []Option
}

// Option is one choice of a form's row: what it says, the value it sends, and whether it is
// the one chosen.
type Option struct {
	Label, Value string
	On           bool
}

type collectionForm struct{ title, on, keep string }

func (u *UI) newCollection(w http.ResponseWriter, r *http.Request, f collectionForm, flash string, problem *Problem) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	set, err := u.routines(ctx)
	p := u.deeper(ctx, set, err, Location{Routine: deeperID, Button: "collection"})
	keeps := u.host.Catalog().Keeps()
	if len(keeps) == 1 && f.keep == "" {
		f.keep = keeps[0].ID
	}
	cb := &CollectionBay{Title: f.title}
	for _, k := range u.listKinds(ctx) {
		cb.Kinds = append(cb.Kinds, Option{Label: humanize(k), Value: k, On: k == f.on})
	}
	for _, k := range keeps {
		cb.Keeps = append(cb.Keeps, Option{Label: k.Title, Value: k.ID, On: k.ID == f.keep})
	}
	p.Bay = Bay{Collection: cb, Title: "New collection"}
	if len(keeps) == 0 {
		p.Bay.Problems = []Problem{{Summary: "Nothing here can keep a collection yet: add a system that keeps lists, such as SilverBullet, in Settings.", Calm: true}}
	}
	if problem != nil {
		p.Bay.Problems = append(p.Bay.Problems, *problem)
	}
	p.Flash = flash
	u.render(w, r.WithContext(ctx), p, http.StatusOK)
}

// makeCollection writes the collection as one of the person's own routines.
func (u *UI) makeCollection(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "making a collection needs an htmx request", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f := collectionForm{title: strings.TrimSpace(r.PostForm.Get("title")), on: r.PostForm.Get("on"), keep: r.PostForm.Get("keep")}
	who := person.Owner
	if p, ok := person.From(r.Context()); ok {
		who = p
	}
	rt, err := u.host.Catalog().MakeCollection(routine.Made{Title: f.title, On: f.on}, f.keep, cmp.Or(who.Name, who.ID))
	if err == nil {
		_, err = u.saveOwn(r.Context(), rt, false)
	}
	if err != nil {
		u.newCollection(w, r, f, "", &Problem{Summary: capital(err.Error()) + "."})
		return
	}
	u.newCollection(w, r, collectionForm{}, "Made: "+rt.Title+". Every "+rt.On+" card has it to add to, and lists of "+rt.On+" can narrow to it.", nil)
}

func capital(s string) string {
	s = strings.TrimSuffix(s, ".")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
