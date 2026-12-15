package ui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/casaide/subroutine/routine"
)

// saveOwn writes rt as one of the person's own routines. A routine of theirs under the same
// name is replaced when over says so; one that is shared, or theirs without over, is not.
// It says "replaced" or "new".
func (u *UI) saveOwn(ctx context.Context, rt *routine.Routine, over bool) (string, error) {
	dir := u.store.personal(whoID(ctx))
	if dir == "" {
		return "", errors.New("Routines can't be kept here: Boldly has no routines folder.")
	}
	path := filepath.Join(dir, rt.Name+".cue")
	_, own := os.Stat(path)
	if set, err := u.routines(ctx); err == nil && set.Get(rt.Name) != nil && (own != nil || !over) {
		return "", fmt.Errorf("There is already a routine called %s. Call this one something else.", rt.Name)
	}
	src, _ := rt.Bytes()
	write, done := writeNew, "new"
	if own == nil {
		write, done = replace, "replaced"
	}
	if err := write(path, src); err != nil {
		return "", errors.New("It couldn't be kept: " + err.Error())
	}
	return done, nil
}

// replace writes over one of the person's own routines, whole or not at all.
func replace(path string, b []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// removeRoutine takes one of the person's own routines away. Its file is kept beside, as
// <name>.cue.removed, which Boldly doesn't read, so it can be had back.
func (u *UI) removeRoutine(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "removing needs an htmx request", http.StatusForbidden)
		return
	}
	name := r.FormValue("name")
	dir := u.store.personal(whoID(r.Context()))
	path := filepath.Join(dir, name+".cue")
	set, _ := u.routines(r.Context())
	var rt *routine.Routine
	if set != nil {
		rt = set.Get(name)
	}
	if dir == "" || !validButton(name) || rt == nil {
		http.Error(w, "no such routine of yours", http.StatusNotFound)
		return
	}
	if err := os.Rename(path, path+".removed"); err != nil {
		http.Error(w, "no such routine of yours", http.StatusNotFound)
		return
	}
	set, err := u.routines(r.Context())
	p := u.deeper(r.Context(), set, err, Location{Routine: deeperID, Button: "routines"})
	p.Flash = "Removed: " + rt.Title + ". Its file is kept as " + name + ".cue.removed."
	w.Header().Set("HX-Push-Url", "/routines/routines")
	u.render(w, r, p, http.StatusOK)
}

// writeNew writes a file that must not exist yet, making its folder if need be.
func writeNew(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is already there", filepath.Base(path))
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// required is how many params a verb can't do without.
func required(cat *routine.Catalog, verb string) int {
	n := 0
	for _, p := range cat.Params(verb) {
		if !p.Optional {
			n++
		}
	}
	return n
}

// listKinds are the kinds of item whose lists a filter or a collection can narrow: those a
// verb the person may call lists and can be given ids to keep to.
func (u *UI) listKinds(ctx context.Context) []string {
	cat := u.host.Catalog()
	kinds := map[string]bool{}
	for _, id := range cat.Verbs() {
		vb, _ := cat.Verb(id)
		if vb.Result != "" && takesIDs(cat, id) && u.host.Allowed(ctx, id) {
			kinds[vb.Result] = true
		}
	}
	return slices.Sorted(maps.Keys(kinds))
}
