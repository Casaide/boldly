package ui

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/casaide/boldly/plugin"
	"github.com/casaide/boldly/view"
)

// playedPath is where this screen's player reports how far it has got.
const playedPath = "played"

// played passes on a report from this screen's player (start, progress, stop) to the media
// source, as the person watching, so their place and what they've watched are kept for every
// screen. Form fields: item, event, at (seconds), paused, ps (the play session). Only htmx-style
// requests are taken (the player sends the header), so another page cannot report here.
func (u *UI) played(w http.ResponseWriter, r *http.Request) {
	verb := view.ProgressVerb
	if r.Header.Get("HX-Request") != "true" || !u.host.Allowed(r.Context(), verb) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ev := view.PlayEvent(r.PostForm.Get("event"))
	at, err := strconv.ParseFloat(r.PostForm.Get("at"), 64)
	if err != nil || math.IsNaN(at) || at < 0 || at > 1e7 {
		at = 0
	}
	switch ev {
	case view.PlayStart, view.PlayProgress, view.PlayStop:
	default:
		http.Error(w, "no such event", http.StatusBadRequest)
		return
	}
	params := map[string]any{"id": r.PostForm.Get("item"), "event": string(ev), "at": int(at), "paused": r.PostForm.Get("paused") == "true"}
	if ps := r.PostForm.Get("ps"); ps != "" {
		params["session"] = ps
	}
	// A report outlives the page that sent it: a stop is sent as the page goes.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 8*time.Second)
	defer cancel()
	if _, err := u.host.Call(ctx, verb, params); err != nil {
		if u.opts.Shelf == nil || !errors.Is(err, plugin.ErrUnavailable) {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		// Watched with no connection: kept here, and told once the source can hear.
		u.opts.Shelf.Hold(r.Context(), r.PostForm.Get("item"), int(at), ev)
	}
	w.WriteHeader(http.StatusNoContent)
}
