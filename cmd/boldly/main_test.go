package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With nothing installed, Boldly opens on the demo's stations; a plugin dropped in the
// folder joins them.
func TestServe(t *testing.T) {
	dir := t.TempDir()
	plugins := filepath.Join(dir, "plugins")
	os.MkdirAll(plugins, 0o755)
	os.WriteFile(filepath.Join(plugins, "hello"), []byte(`#!/bin/sh
if [ "$1" = manifest ]; then echo '{"name":"hello","version":"0.1.0","verbs":{"hello.say":{"title":"Say hello","tier":"read","params":{}}}}'; exit 0; fi
cat >/dev/null; echo '{"said":"hello"}'
`), 0o755)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h, err := serve(ctx, config{plugins: plugins, routines: filepath.Join(dir, "routines"), state: filepath.Join(dir, "state"), demo: true})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	get := func(path string) string {
		t.Helper()
		res, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if home := get("/home"); !strings.Contains(home, ">Films<") || !strings.Contains(home, ">Machine<") {
		t.Errorf("the demo's stations aren't there")
	}
	if adapters := get("/routines/adapters"); !strings.Contains(adapters, "hello.say") || !strings.Contains(adapters, "radio.scan") {
		t.Errorf("adapters: the plugin or the demo is missing")
	}
}

// The README's example: the plants plugin brings its station, and watering the dry one
// changes what the station says.
func TestPlantsExample(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	h, err := serve(ctx, config{plugins: "../../examples/plugins", routines: filepath.Join(dir, "routines")})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	get := func(path string) string {
		t.Helper()
		res, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	page := get("/plants")
	for _, want := range []string{"Basil", "22% wet", "1 needs a look", `hx-post="/act/plant.water"`} {
		if !strings.Contains(page, want) {
			t.Errorf("plants station: missing %q", want)
		}
	}
	req, _ := http.NewRequest("POST", srv.URL+"/act/plant.water", strings.NewReader(url.Values{"params": {`{"id":"basil"}`}, "back": {"/plants"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true") // presses only come from the page
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("water: %s", res.Status)
	}
	if page := get("/plants"); !strings.Contains(page, "90% wet") || strings.Contains(page, "needs a look") {
		t.Errorf("watering the basil didn't show")
	}
}
