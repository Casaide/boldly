package ui

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/casaide/boldly/skins"
)

// Theme is one look Boldly can wear: a folder with skin.css (and skin.js, sounds, fonts). Each
// one expresses the same roles (docs/roles.md) its own way.
type Theme struct {
	Name  string // its folder's name, in /skin/<name>/
	Label string // what Settings calls it
	FS    fs.FS
	Sound bool // it makes sounds, so they can be turned off
	// Frame is the theme whose placement (its layout.css: where every station, bank and button
	// sits, and how big) this one wears, loaded before its skin.css, which is look only. So the
	// buttons stay where people know them, whatever the theme. "" lays out itself (Plain).
	Frame string
}

// Banks is the placement the themes built on Boldly's banks wear: the Boldly theme's
// layout.css (the stations down the side, the bank under the bay, the alerts and the status
// bar along the foot). A theme of your own wears it with Frame: Banks.
const Banks = "boldly"

// builtinThemes are the themes every Boldly has, the default first.
func builtinThemes() []Theme {
	plain, _ := fs.Sub(embedded, "skin")
	phosphor, _ := fs.Sub(skins.Phosphor, "phosphor")
	boldly, _ := fs.Sub(skins.Boldly, "boldly")
	neon, _ := fs.Sub(skins.Neon, "neon")
	return []Theme{
		{Name: "plain", Label: "Plain", FS: plain},
		{Name: "boldly", Label: "Boldly", FS: boldly, Frame: Banks, Sound: true},
		{Name: "phosphor", Label: "Phosphor", FS: phosphor, Frame: Banks, Sound: true},
		{Name: "neon", Label: "Neon", FS: neon, Frame: Banks, Sound: true},
	}
}

// themesWith are the built-in themes, then more (Options.Themes), then the -skin folder: it is
// the default, and takes the place of a theme of the same name (a skin being worked on) or
// joins the list.
func themesWith(dir string, more ...Theme) ([]Theme, string, error) {
	all := append(builtinThemes(), more...)
	if dir == "" {
		return all, all[0].Name, nil
	}
	if slices.ContainsFunc(all, func(t Theme) bool { return t.Name == dir }) {
		return all, dir, nil // a theme by name rather than a folder
	}
	if _, err := os.Stat(filepath.Join(dir, "skin.css")); err != nil {
		return nil, "", err
	}
	name := strings.ToLower(filepath.Base(filepath.Clean(dir)))
	if !themeName.MatchString(name) {
		name = "own"
	}
	// A folder of someone's own may make sounds (its skin.js): Settings offers to turn them off.
	own := Theme{Name: name, Label: strings.ToUpper(name[:1]) + name[1:], FS: os.DirFS(dir), Sound: true}
	if i := slices.IndexFunc(all, func(t Theme) bool { return t.Name == name }); i >= 0 {
		own.Label, own.Sound, own.Frame = all[i].Label, all[i].Sound, all[i].Frame
		all[i] = own
	} else {
		all = append(all, own)
	}
	return all, name, nil
}

var themeName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

func (u *UI) themeNamed(name string) (Theme, bool) {
	i := slices.IndexFunc(u.themes, func(t Theme) bool { return t.Name == name })
	if i < 0 {
		return Theme{}, false
	}
	return u.themes[i], true
}

// theme is the theme of the person asking: theirs if they chose one, else the default.
func (u *UI) theme(ctx context.Context) Theme {
	if t, ok := u.themeNamed(u.chosen.get(whoID(ctx))); ok {
		return t
	}
	t, _ := u.themeNamed(u.defTheme)
	return t
}

// serveSkin serves /skin/<theme>/<file>, and /skin/<file> from the default theme. A theme
// without a script has an empty one, so every page can ask for it.
func (u *UI) serveSkin(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/skin/")
	t, _ := u.themeNamed(u.defTheme)
	if name, file, ok := strings.Cut(rest, "/"); ok {
		if named, found := u.themeNamed(name); found {
			t, rest = named, file
		} else if themeName.MatchString(name) && !strings.Contains(name, ".") {
			if _, err := fs.Stat(t.FS, name); err != nil { // not a folder of the default theme either
				http.NotFound(w, r)
				return
			}
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	if rest == "skin.js" {
		if _, err := fs.Stat(t.FS, rest); err != nil {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write([]byte("// This theme has no script.\n"))
			return
		}
	}
	http.ServeFileFS(w, r, t.FS, path.Clean(rest))
}

// themeChoices keeps each person's theme: in <State>/theme/<person id>, or only while Boldly
// runs where it keeps no data.
type themeChoices struct {
	dir string
	mu  sync.Mutex
	by  map[string]string
}

func (c *themeChoices) get(who string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.by[who]; ok {
		return v
	}
	if c.dir == "" || !themeName.MatchString(who) {
		return ""
	}
	b, _ := os.ReadFile(filepath.Join(c.dir, who))
	v := strings.TrimSpace(string(b))
	if c.by == nil {
		c.by = map[string]string{}
	}
	c.by[who] = v
	return v
}

func (c *themeChoices) set(who, theme string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.by == nil {
		c.by = map[string]string{}
	}
	c.by[who] = theme
	if c.dir == "" || !themeName.MatchString(who) {
		return nil
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, who), []byte(theme+"\n"), 0o644)
}
