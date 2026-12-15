package ui

import (
	"context"
	"html/template"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/system"
)

// SystemsBay is the part of Settings › Sources that adds a system: a kind and its address.
// Nothing is built into Boldly: every system it reads is added here or in config.json.
type SystemsBay struct {
	// Export is where another Boldly (or a phone, from the QR) takes this one's setup.
	Export string
	QR     template.HTML
	Kinds  []system.Kind
	Added  []AddedSystem
	Error  string // why the last add was refused, said beside the form
	URL    string // what was typed, kept when refused
	Kind   string
}

// AddedSystem is a system added here, with the press that removes it.
type AddedSystem struct {
	Title, URL, Kind string
}

// originKey carries the scheme and host a request came in on: where this Boldly is, as another
// device would reach it.
type originKey struct{}

// mayAddSystems: only an admin changes what the whole house reads from.
func (u *UI) mayAddSystems(ctx context.Context) bool {
	return u.opts.Systems != nil && person.Allowed(ctx, person.Admin)
}

func (u *UI) systemsBay(ctx context.Context, refused string) *SystemsBay {
	if !u.mayAddSystems(ctx) {
		return nil
	}
	b := &SystemsBay{Kinds: u.opts.Systems.Kinds(), Error: refused}
	if o, _ := ctx.Value(originKey{}).(string); o != "" {
		b.Export = o + "/settings/setup.cue"
		b.QR = qrSVG(b.Export)
	}
	added, err := u.opts.Systems.Added()
	if err != nil && b.Error == "" {
		b.Error = err.Error()
	}
	for _, sys := range added {
		title := sys.Kind
		if i := slices.IndexFunc(b.Kinds, func(k system.Kind) bool { return k.ID == sys.Kind }); i >= 0 {
			title = b.Kinds[i].Title
		}
		b.Added = append(b.Added, AddedSystem{Title: title, URL: sys.URL, Kind: sys.Kind})
	}
	return b
}

// addSystem adds the system the form names, or removes one (remove=kind), and builds Boldly
// again with it. An added system with accounts to link goes on to linking yours.
func (u *UI) addSystem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Header.Get("HX-Request") != "true" { // like every act: no cross-site form posts
		http.Error(w, "adding a system needs an htmx request", http.StatusForbidden)
		return
	}
	if !u.mayAddSystems(ctx) {
		http.Error(w, "only an admin adds systems", http.StatusForbidden)
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		r.ParseMultipartForm(system.MaxSetup)
	} else {
		r.ParseForm()
	}
	to := "/settings/sources"
	var err error
	var took *system.Imported
	if kind := r.PostFormValue("remove"); kind != "" {
		err = u.opts.Systems.Remove(kind)
	} else if from := strings.TrimSpace(r.PostFormValue("from")); from != "" {
		var im system.Imported
		im, err = u.opts.Systems.Pull(ctx, from)
		took = &im
	} else if f, _, ferr := r.FormFile("setup"); ferr == nil {
		b, rerr := io.ReadAll(io.LimitReader(f, system.MaxSetup+1))
		f.Close()
		var im system.Imported
		if err = rerr; err == nil {
			im, err = u.opts.Systems.Import(b, "")
		}
		took = &im
	} else {
		sys := system.System{Kind: r.PostFormValue("kind"), URL: r.PostFormValue("url")}
		err = u.opts.Systems.Add(sys)
		kinds := u.opts.Systems.Kinds()
		if i := slices.IndexFunc(kinds, func(k system.Kind) bool { return k.ID == sys.Kind }); err == nil && i >= 0 && kinds[i].Account && u.opts.Links != nil {
			to = "/" + accountsID + "/" + sys.Kind
		}
	}
	if err != nil {
		loc := Location{Routine: settingsID, Button: "sources"}
		set, _ := u.routines(ctx)
		p, _ := u.settings(ctx, set, loc)
		p.Bay.Settings.Systems = u.systemsBay(ctx, err.Error())
		p.Bay.Settings.Systems.URL, p.Bay.Settings.Systems.Kind = r.PostFormValue("url"), r.PostFormValue("kind")
		u.render(w, r, p, http.StatusOK) // said in the bay, which htmx swaps only on a 200
		return
	}
	if took != nil {
		// Linking comes next where something imported has accounts: the first such kind.
		kinds := u.opts.Systems.Kinds()
		for _, k := range took.Systems {
			if i := slices.IndexFunc(kinds, func(x system.Kind) bool { return x.ID == k }); i >= 0 && kinds[i].Account && u.opts.Links != nil {
				to = "/" + accountsID + "/" + k
				break
			}
		}
	}
	// The next page is the new Boldly's: this one was built before the system was added.
	w.Header().Set("HX-Redirect", to)
}

// exportSetup hands this Boldly's setup to another: its systems and routines, never a secret.
func (u *UI) exportSetup(w http.ResponseWriter, r *http.Request) {
	if !u.mayAddSystems(r.Context()) {
		http.Error(w, "only an admin exports the setup", http.StatusForbidden)
		return
	}
	b, err := u.opts.Systems.Export()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="boldly-setup.cue"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}
