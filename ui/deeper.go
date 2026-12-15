package ui

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/routine"
)

// deeperID is the Routines place, reached by the button at the bottom left of every page.
const deeperID = "routines"

// Deeper is the Routines place: every routine, and every adapter with its verbs.
type Deeper struct {
	Showing  string // "routines" or "adapters"
	Routines []RoutineInfo
	Adapters []routine.Adapter
}

// RoutineInfo is one routine as Routines lists it.
type RoutineInfo struct {
	Name, Title, Place, URL string
	Inside                  string // its steps, in the composer
	Buttons                 []string
	Own                     bool // the person's own: they may remove it
}

func (u *UI) deeper(ctx context.Context, set *routine.Set, loadErr error, loc Location) Page {
	p := u.frame(ctx, set, loc, "Routines")
	// not "Routines" again: the page is called that
	p.Buttons = []Crumb{{"Compose", "/" + composePath}, {"New collection", "/" + collectionPath}, {"Each routine", "/routines/routines"}, {"Adapters", "/routines/adapters"}}
	d := &Deeper{Showing: "routines"}
	at := 2
	switch loc.Button {
	case "adapters":
		d.Showing, at = "adapters", 3
	case "compose":
		at = 0
	case "collection":
		at = 1
	}
	p.Current = p.Buttons[at].URL
	p.Chain = append(p.Chain, Crumb{p.Buttons[at].Label, p.Current})
	if loadErr != nil {
		p.Bay.Problems = []Problem{{Summary: "The routines can't be loaded.", Detail: loadErr.Error()}}
	}
	if set != nil {
		for _, r := range set.All() {
			info := RoutineInfo{Name: r.Name, Title: r.Title, Place: r.Place, URL: "/" + r.Name}
			if dir := u.store.personal(whoID(ctx)); dir != "" {
				_, err := os.Stat(filepath.Join(dir, r.Name+".cue"))
				info.Own = err == nil
			}
			for _, b := range r.Buttons() {
				info.Buttons = append(info.Buttons, b.Title)
			}
			info.Inside = insideURL(r, info.Own)
			d.Routines = append(d.Routines, info)
		}
	}
	// The ones to run first: the rest are on screen already, as stations, the bar or readouts.
	slices.SortStableFunc(d.Routines, func(a, b RoutineInfo) int { return cmp.Compare(placed(a.Place), placed(b.Place)) })
	d.Adapters = u.host.Catalog().Adapters()
	p.Bay.Deeper = d
	return p
}

// placed is 0 for a routine reached only from Routines, 1 for one placed on screen.
func placed(place string) int {
	if place == "" {
		return 0
	}
	return 1
}

// insideURL opens a routine's steps in the composer, where a routine it runs opens in turn.
// One of the person's own keeps its title, so Save puts it back; any other is a copy to
// name before it is kept.
func insideURL(r *routine.Routine, own bool) string {
	d := compose.Draft{Every: r.EveryText(), On: r.On, Item: r.Item, Steps: r.Steps(), Params: r.ParamNames()}
	if own {
		d.Title = r.Title
	}
	s := composeState{d: d, cur: strconv.Itoa(len(d.Steps))}
	return s.url()
}
