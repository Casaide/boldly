package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"

	"github.com/casaide/boldly/view"

	"github.com/casaide/subroutine/routine"
)

// StationReadout is a station's short reading in the column: "1 crit", "3 of 3 up".
type StationReadout struct {
	Text  string
	State view.State
}

// stationReadouts reads each station's first button, all at once, and keeps the result so a
// page draws the column without waiting. The event stream reads them again. A read that
// fails for another reason than its source being away keeps what the station said before.
func (u *UI) stationReadouts(ctx context.Context, set *routine.Set) map[string]StationReadout {
	out := map[string]StationReadout{}
	if set == nil {
		return out
	}
	who, _ := person.From(ctx)
	u.readoutsMu.Lock()
	before := u.stationCache[who.ID]
	u.readoutsMu.Unlock()
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, b := range u.firstReads(ctx, set) {
		wg.Add(1)
		go func(name string, b routine.Button) {
			defer wg.Done()
			v, err := u.read(ctx, b)
			r := before[name]
			switch {
			case err == nil:
				r = summary(v)
			case errors.Is(err, plugin.ErrUnavailable):
				r = StationReadout{Text: "away", State: view.StateOff} // its source is away and said nothing yet
			}
			mu.Lock()
			out[name] = r
			mu.Unlock()
		}(name, b)
	}
	wg.Wait()
	u.readoutsMu.Lock()
	if u.stationCache == nil {
		u.stationCache = map[string]map[string]StationReadout{}
	}
	u.stationCache[who.ID] = out
	u.readoutsMu.Unlock()
	return out
}

// firstReads is each station's first read button, by station.
func (u *UI) firstReads(ctx context.Context, set *routine.Set) map[string]routine.Button {
	out := map[string]routine.Button{}
	for _, st := range u.stations(ctx, set) {
		for _, b := range st.Buttons() {
			if vb, ok := u.host.Catalog().Verb(b.Call); ok && vb.Tier == "read" && u.host.Allowed(ctx, b.Call) {
				out[st.Name] = b
				break
			}
		}
	}
	return out
}

// cachedReadouts is the last station readouts, never waiting long on a source: the first
// time, what each source last said (kept across restarts), the rest read for quickWait in all;
// what is still missing is read on behind, and the event stream brings it.
func (u *UI) cachedReadouts(ctx context.Context, set *routine.Set) map[string]StationReadout {
	who, _ := person.From(ctx)
	u.readoutsMu.Lock()
	c := u.stationCache[who.ID]
	u.readoutsMu.Unlock()
	if c != nil {
		return c
	}
	qctx, cancel := quick(ctx)
	defer cancel()
	out := u.stationReadouts(qctx, set)
	for name := range u.firstReads(ctx, set) {
		if out[name].Text == "" {
			go func() {
				rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
				defer cancel()
				u.stationReadouts(rctx, set)
			}()
			break
		}
	}
	return out
}

// summary says a view in a few characters: what is wrong first, else how much is up, else
// how many. A card gives its value; an empty list is calm.
func summary(v view.View) StationReadout {
	var states []view.State
	switch v.Kind {
	case view.KindList:
		for _, it := range v.List.Items {
			states = append(states, it.State)
		}
	case view.KindTasks:
		open := 0
		for _, t := range v.Tasks.Items {
			if !t.Done {
				open++
			}
		}
		if open == 0 {
			return StationReadout{Text: "calm", State: view.StateOK}
		}
		return StationReadout{Text: fmt.Sprintf("%d open", open)}
	case view.KindCard, view.KindDocument:
		return StationReadout{Text: v.Card.Value, State: v.Card.State}
	case view.KindChart:
		if len(v.Chart.Lines) > 0 && len(v.Chart.Lines[0].Values) > 0 {
			l := v.Chart.Lines[0]
			return StationReadout{Text: figures(l.Values[len(l.Values)-1]) + v.Chart.Unit}
		}
	}
	if len(states) == 0 {
		return StationReadout{Text: "calm", State: view.StateOK}
	}
	n := map[view.State]int{}
	for _, s := range states {
		n[s]++
	}
	switch {
	case n[view.StateCrit] > 0:
		return StationReadout{Text: fmt.Sprintf("%d crit", n[view.StateCrit]), State: view.StateCrit}
	case n[view.StateWarn] > 0:
		return StationReadout{Text: fmt.Sprintf("%d warn", n[view.StateWarn]), State: view.StateWarn}
	case n[view.StateOK]+n[view.StateOff] > 0:
		st := view.StateOK
		if n[view.StateOff] > 0 {
			st = view.StateWarn
		}
		return StationReadout{Text: fmt.Sprintf("%d of %d up", n[view.StateOK], len(states)), State: st}
	case n[view.StatePlaying] > 0:
		return StationReadout{Text: fmt.Sprintf("%d playing", n[view.StatePlaying]), State: view.StatePlaying}
	}
	if v.Kind == view.KindList && v.List.Total > len(states) {
		return StationReadout{Text: fmt.Sprint(v.List.Total)} // all there are, not one page
	}
	return StationReadout{Text: fmt.Sprint(len(states))}
}

// figures is x in three significant figures, or as a whole number once it has more digits
// than that, so a readout never reads 1.52e+04.
func figures(x float64) string {
	if math.Abs(x) >= 1000 {
		return strconv.FormatFloat(math.Round(x), 'f', 0, 64)
	}
	return strconv.FormatFloat(x, 'g', 3, 64)
}
