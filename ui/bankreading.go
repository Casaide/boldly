package ui

import (
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/casaide/boldly/person"
)

// readingID is the path a bank button's short reading comes from: /reading/{routine}/{button}.
const readingID = "reading"

// bankFresh is how long a bank button's reading is kept: pressing about a station reads
// each button once, not on every press.
const bankFresh = 20 * time.Second

type bankReading struct {
	r  StationReadout
	at time.Time
}

var readingTpl = template.Must(template.New("r").Parse(`<small class="reading{{with .State}} {{.}}{{end}}">{{.Text}}</small>`))

// reading answers a bank button's short reading: what it would show, in a few characters.
func (u *UI) reading(w http.ResponseWriter, r *http.Request, path string) {
	name, id, _ := strings.Cut(path, "/")
	ctx := r.Context()
	set, err := u.routines(ctx)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rt := set.Get(name)
	if rt == nil {
		http.NotFound(w, r)
		return
	}
	for _, b := range u.buttons(ctx, rt) {
		if b.ID != id {
			continue
		}
		if vb, ok := u.host.Catalog().Verb(b.Call); !ok || vb.Tier != "read" {
			break
		}
		who, _ := person.From(ctx)
		key := who.ID + " " + path
		u.readoutsMu.Lock()
		c, ok := u.bankCache[key]
		u.readoutsMu.Unlock()
		if !ok || time.Since(c.at) > bankFresh {
			// What it said before stands while a read fails; never "?".
			was := c.r
			if !ok {
				if v, seen := u.glance(ctx, b); seen {
					was = summary(v)
				}
			}
			c = bankReading{was, time.Now()}
			if v, err := u.read(ctx, b); err == nil {
				c.r = summary(v)
			}
			u.readoutsMu.Lock()
			if u.bankCache == nil {
				u.bankCache = map[string]bankReading{}
			}
			u.bankCache[key] = c
			u.readoutsMu.Unlock()
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		readingTpl.Execute(w, under(c.r, b.Title))
		return
	}
	http.NotFound(w, r)
}

// under is a station's short reading as it reads under a button called title: an empty list
// is "calm" for a station but simply none under a button, and the button's name isn't said
// again ("1 playing" under Playing is "1").
func under(r StationReadout, title string) StationReadout {
	if r.Text == "calm" {
		r.Text = "none"
	}
	if t, ok := strings.CutSuffix(r.Text, " "+strings.ToLower(title)); ok {
		r.Text = t
	}
	return r
}
