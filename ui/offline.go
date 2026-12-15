package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"

	"github.com/casaide/boldly/person"
)

// Boldly away from home: the service worker (static/sw.js) keeps the frame's files, the last
// copy of each page opened, and the list changes made while Boldly can't be reached. The
// server's part is to tell it what to keep and whose it is.
const (
	// whoHeader names, opaquely, whose a page is: the worker forgets every page it kept
	// when it changes, so one person's pages are never shown to another.
	whoHeader = "X-Boldly-Who"
	// changedHeader marks a press refused because what it changes changed meanwhile.
	changedHeader = "X-Boldly-Problem"
)

// whose marks the response with whose it is.
func whose(w http.ResponseWriter, r *http.Request) {
	id := "nobody"
	if p, ok := person.From(r.Context()); ok {
		id = "person:" + p.ID
	}
	sum := sha256.Sum256([]byte("boldly who " + id))
	w.Header().Set(whoHeader, hex.EncodeToString(sum[:8]))
}

// serviceWorker serves sw.js with what it needs to know first: a version that changes with
// every file it keeps, those files, and the presses that may wait.
func (u *UI) serviceWorker(w http.ResponseWriter) {
	b, _ := embedded.ReadFile("static/sw.js")
	files, version := u.assets()
	var waits []string
	cat := u.host.Catalog()
	for _, id := range cat.Verbs() {
		if v, _ := cat.Verb(id); v.Wait {
			waits = append(waits, id)
		}
	}
	pre, _ := json.Marshal(map[string]any{"version": version, "assets": files, "waits": waits, "theme": u.defTheme})
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte("const BOLDLY = " + string(pre) + ";\n"))
	w.Write(b)
}

// assets are the frame's files, as their URLs, and a version from what they hold.
func (u *UI) assets() ([]string, string) {
	h := sha256.New()
	var files []string
	tops := []string{"static"}
	fss := map[string]fs.FS{"static": u.files["static"]}
	for _, t := range u.themes {
		tops = append(tops, "skin/"+t.Name)
		fss["skin/"+t.Name] = t.FS
	}
	for _, top := range tops {
		fsys := fss[top]
		fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			base := path.Base(p)
			if err != nil || d.IsDir() || base == "sw.js" || strings.HasPrefix(base, ".") || strings.Contains(base, ".before-") || path.Ext(base) == ".md" || path.Ext(base) == ".txt" {
				return nil
			}
			b, err := fs.ReadFile(fsys, p)
			if err != nil {
				return nil
			}
			files = append(files, "/"+top+"/"+p)
			h.Write([]byte(top + "/" + p + "\x00"))
			h.Write(b)
			return nil
		})
	}
	sort.Strings(files)
	return files, hex.EncodeToString(h.Sum(nil))[:12]
}
