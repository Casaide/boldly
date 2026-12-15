package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
)

// Problem is a failure as the bay shows it: a calm sentence, and the raw detail (addresses,
// status codes) folded away behind "Why this?".
type Problem struct {
	Summary string
	Detail  string
	Link    *Crumb // what to do about it, if anything
	Calm    bool   // something away rather than wrong: said as a notice, never an alarm
	Away    string // the source that is away, said once on a page however many reads met it
}

// onceEach keeps the first notice of each away source: a page reads a source several times
// (its list, then the item on it), and one note says it is away.
func onceEach(ps []Problem) []Problem {
	seen := map[string]bool{}
	out := ps[:0:0]
	for _, p := range ps {
		if p.Away != "" {
			if seen[p.Away] {
				continue
			}
			seen[p.Away] = true
		}
		out = append(out, p)
	}
	return out
}

// awayProblem is a read of a source that is unavailable: calm, since Boldly works without it.
// When the source answered the same before, the bay shows that, and this says from when.
func (u *UI) awayProblem(un *adapter.Unavailable) Problem {
	if un.Last != nil {
		return Problem{Summary: fmt.Sprintf("%s is unavailable: this is what it said at %s.", un.Source, u.clock(un.LastAt)), Detail: un.Reason, Calm: true, Away: un.Source}
	}
	return Problem{Summary: fmt.Sprintf("%s is unavailable since %s. The rest of Boldly works; this comes back by itself.", un.Source, u.clock(un.Since)), Detail: un.Reason, Calm: true, Away: un.Source}
}

// clock is a time as the bay says it: the time today, the day and time before.
func (u *UI) clock(t time.Time) string {
	if now := u.opts.Now(); t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}

// readProblem is a failed read of verb.
func (u *UI) readProblem(verb string, err error) Problem {
	if un := (*adapter.Unavailable)(nil); errors.As(err, &un) {
		return u.awayProblem(un)
	}
	if p, ok := u.relinkProblem(verb, err); ok {
		return p
	}
	return Problem{Summary: u.host.Source(verb) + " can't be reached right now.", Detail: err.Error()}
}

// actProblem is a failed press.
func (u *UI) actProblem(verb, label string, err error) Problem {
	if errors.Is(err, plugin.ErrChanged) {
		return Problem{Summary: "The page changed since you opened it, so nothing was written.", Detail: err.Error(), Link: &Crumb{"Reload", ""}}
	}
	if label == "" {
		label = "That"
	}
	return Problem{Summary: label + " didn't work: " + u.host.Source(verb) + " said no.", Detail: err.Error()}
}

// itemTrouble says why an item couldn't be opened, over the list shown in its place: its
// source too slow to answer, or what it said. An item is never called gone on a guess.
func itemTrouble(err error, source string) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		if source == "" {
			source = "its source"
		}
		return "Couldn't open it: " + source + " didn't answer in time. Try again."
	}
	return "Couldn't open it (" + plainErr(err) + "); showing the whole list."
}
