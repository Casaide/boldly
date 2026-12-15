package ui

import (
	"fmt"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/view"
)

// Why says what made a page: the routine and button behind it, and what they ask of which
// adapter. A page Boldly makes itself (Settings, Routines, accounts) has none.
type Why struct {
	Lines  []string
	Detail string // the routine and verb by name, for whoever changes them
}

// focusLine says what Quiet alerts does; "Why this?" always ends with it.
const focusLine = "Quiet alerts shows only critical alerts on this screen. The others are hidden, and counted, until you press it again or 4 hours pass without a press."

// whyOf is what made the page showing button b of routine rt.
func (u *UI) whyOf(rt *routine.Routine, b routine.Button) *Why {
	w := &Why{}
	cat := u.host.Catalog()
	switch {
	case b.Call != "":
		what := b.Call
		if v, ok := cat.Verb(b.Call); ok && v.Title != "" {
			what = v.Title
		}
		from := ""
		if o, ok := cat.Owner(b.Call); ok {
			from = ", from " + o.Adapter
		}
		w.Lines = append(w.Lines, fmt.Sprintf("“%s” on the %s screen shows %s%s.", b.Title, rt.Title, what, from))
	case b.Run != "":
		w.Lines = append(w.Lines, fmt.Sprintf("“%s” on the %s screen opens %s.", b.Title, rt.Title, b.Run))
	}
	w.Detail = "Routine " + rt.Name
	if b.Call != "" {
		w.Detail += " · " + b.Call
	}
	return w
}

// focusBar splits the alert rows for Focus: the critical ones, the rest held.
func focusBar(bar *AlertBar, rows []view.Item) {
	var crit []view.Item
	for _, r := range rows {
		if r.State == view.StateCrit {
			crit = append(crit, r)
		}
	}
	bar.FocusTotal, bar.Held = len(crit), len(rows)-len(crit)
	if len(crit) > maxAlertRows {
		bar.FocusMore, crit = len(crit)-maxAlertRows, crit[:maxAlertRows]
	}
	bar.FocusRows = crit
}
