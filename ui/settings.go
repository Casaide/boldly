package ui

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/view"
)

// settingsID is the Settings station, on every Boldly after the routines' own.
const settingsID = "settings"

// SettingsBay is one page of Settings.
type SettingsBay struct {
	Showing string // screen, sources, alerts, about
	Sound   bool   // the skin makes sounds, so they can be turned off
	Screen  Screen // what this screen chose
	Themes  []Theme
	Sources []adapter.SourceState
	Systems *SystemsBay  // adding a system, for whoever may
	Clear   *view.Button // clears acks and silences
	About   []Row
}

// Row is a label and its value.
type Row struct{ Label, Value string }

// settingsPages are Settings' buttons, in order; alerts only for whoever may clear them.
func (u *UI) settingsPages(ctx context.Context) []Crumb {
	out := []Crumb{{"This screen", "/settings/screen"}, {"Sources", "/settings/sources"}}
	if u.canClear(ctx) {
		out = append(out, Crumb{"Alerts", "/settings/alerts"})
	}
	return append(out, Crumb{"About", "/settings/about"})
}

func (u *UI) canClear(ctx context.Context) bool {
	_, ok := u.host.Catalog().Verb("alert.clear")
	return ok && u.host.Allowed(ctx, "alert.clear")
}

// settings lays out the Settings page loc names.
func (u *UI) settings(ctx context.Context, set *routine.Set, loc Location) (Page, int) {
	p := u.frame(ctx, set, loc, "Settings")
	p.Buttons = u.settingsPages(ctx)
	var here *Crumb
	for i := range p.Buttons {
		if p.Buttons[i].URL == "/settings/"+loc.Button {
			here = &p.Buttons[i]
		}
	}
	if here == nil {
		p.Bay.Problems = []Problem{{Summary: "There is no such page in Settings."}}
		return p, http.StatusNotFound
	}
	p.Current = here.URL
	p.Chain = append(p.Chain, *here)
	bay := &SettingsBay{Showing: loc.Button, Screen: loc.Screen}
	switch loc.Button {
	case "screen":
		bay.Sound, bay.Themes, bay.Screen.Theme = u.theme(ctx).Sound, u.themes, u.theme(ctx).Name
	case "sources":
		// Those not answering first: that's what someone comes here to see.
		bay.Sources = slices.Clone(u.host.SourceList(ctx))
		slices.SortStableFunc(bay.Sources, func(a, b adapter.SourceState) int {
			switch {
			case a.OK == b.OK:
				return 0
			case !a.OK:
				return -1
			}
			return 1
		})
		bay.Systems = u.systemsBay(ctx, "")
	case "alerts":
		bay.Clear = &view.Button{Label: "Clear acks and silences", Verb: "alert.clear", Params: "{}", Confirm: true, Danger: true}
	case "about":
		bay.About = u.about(ctx)
	}
	p.Bay.Title, p.Bay.Settings = here.Label, bay
	return p, http.StatusOK
}

// about is what this Boldly is and where it runs.
func (u *UI) about(ctx context.Context) []Row {
	rows := []Row{}
	version := "a development build"
	if bi, ok := debug.ReadBuildInfo(); ok {
		var rev, at, dirty string
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.time":
				at = s.Value
			case "vcs.modified":
				if s.Value == "true" {
					dirty = ", with changes"
				}
			}
		}
		if len(rev) >= 7 {
			version = rev[:7] + dirty
			if at != "" {
				version += " · " + strings.Replace(strings.TrimSuffix(at, "Z"), "T", " ", 1)
			}
		}
	}
	rows = append(rows, Row{"Boldly", version}, Row{"Go", strings.TrimPrefix(runtime.Version(), "go") + " · " + runtime.GOOS + "/" + runtime.GOARCH})
	if h, err := os.Hostname(); err == nil {
		rows = append(rows, Row{"Runs on", strings.TrimSuffix(h, ".local")})
	}
	if who, ok := person.From(ctx); ok && who.ID != person.Owner.ID {
		rows = append(rows, Row{"You", who.Name + " · " + string(who.Role)})
	} else {
		rows = append(rows, Row{"People", "one: whoever reaches this Boldly"})
	}
	if d, ok := person.DeviceFrom(ctx); ok {
		rows = append(rows, Row{"This screen", d.Name})
	}
	var dirs []string
	for _, d := range u.opts.Routines {
		dirs = append(dirs, filepath.Base(d))
	}
	rows = append(rows, Row{"Routines", "the " + strings.Join(dirs, ", ") + " folder"})
	ok, all := u.host.Sources(ctx)
	rows = append(rows, Row{"Sources", strconv.Itoa(ok) + " of " + strconv.Itoa(all) + " answering"})
	return rows
}
