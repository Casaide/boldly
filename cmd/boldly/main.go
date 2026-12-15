// Command boldly serves Boldly: the stations, the composer and every routine, over the
// plugins it finds. With nothing installed it runs on the demo plugins (a made-up film
// library, notes, a machine and a phone's radio), so there is something to press.
//
//	go run ./cmd/boldly                         # the demo, at http://127.0.0.1:8787
//	go run ./cmd/boldly -demo=false             # only your plugins
//	go run ./cmd/boldly -skin skins/neon        # start everyone on another look
//
// Plugins are executables in -plugins, the same folder the sub command reads, so a plugin
// you write for one is in the other. Routines are .cue files in -routines.
package main

import (
	"cmp"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/casaide/subroutine/std"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/demo"
	"github.com/casaide/boldly/notice"
	"github.com/casaide/boldly/plugin"
	"github.com/casaide/boldly/ui"
)

func main() {
	listen := flag.String("listen", cmp.Or(os.Getenv("BOLDLY_LISTEN"), "127.0.0.1:8787"), "address to serve on (or BOLDLY_LISTEN)")
	plugins := flag.String("plugins", cmp.Or(os.Getenv("SUBROUTINE_PLUGINS"), home(".local/share/subroutine/plugins")), "folder of plugin executables, shared with sub (or SUBROUTINE_PLUGINS)")
	routines := flag.String("routines", cmp.Or(os.Getenv("BOLDLY_ROUTINES"), home(".config/boldly/routines")), "folder of routine .cue files (or BOLDLY_ROUTINES)")
	state := flag.String("state", cmp.Or(os.Getenv("BOLDLY_STATE"), home(".local/state/boldly")), `folder Boldly keeps its own data in: what sources last said, what routines remember; "" for memory only (or BOLDLY_STATE)`)
	skin := flag.String("skin", cmp.Or(os.Getenv("BOLDLY_SKIN"), "boldly"), "theme everyone starts on: boldly, neon, phosphor, plain, or a folder with skin.css of your own; people choose their own in Settings (or BOLDLY_SKIN)")
	withDemo := flag.Bool("demo", true, "include the demo plugins")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h, err := serve(ctx, config{plugins: *plugins, routines: *routines, state: *state, skin: *skin, demo: *withDemo})
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Addr: *listen, Handler: h}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	log.Printf("Boldly at http://%s", *listen)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

type config struct {
	plugins, routines, state, skin string
	demo                           bool
}

// serve builds Boldly over its plugins and starts its upkeep, which ends with ctx.
func serve(ctx context.Context, c config) (http.Handler, error) {
	for _, dir := range []string{c.plugins, c.routines} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	runner := &plugin.Runner{Dir: c.plugins, Funcs: map[string]plugin.Func{}}
	if c.demo {
		d := demo.New()
		d.SetAlert(true) // the machine has something to say, so the alert bar shows
		for name, fn := range d.Plugins() {
			runner.Funcs[name] = fn
		}
	}
	for name, fn := range std.Plugins() {
		runner.Funcs[name] = fn
	}
	for name, fn := range std.Effects(std.Real()) {
		runner.Funcs[name] = fn
	}
	board := &notice.Board{Dir: c.state}
	runner.Funcs[notice.Name] = board.Plugin()
	host, err := adapter.New(ctx, runner)
	if err != nil {
		return nil, err
	}
	if c.state != "" {
		if err := host.KeepIn(c.state); err != nil {
			return nil, err
		}
	}
	u, err := ui.New(host, ui.Options{Skin: c.skin, Routines: []string{c.routines}, State: c.state})
	if err != nil {
		return nil, err
	}
	go u.Schedule(ctx, 15*time.Second) // routines that start by themselves
	go upkeep(ctx, host)
	return u, nil
}

// upkeep asks every 30 s which sources answer and reads the pick sources again, and keeps
// the last answers; once more as ctx ends.
func upkeep(ctx context.Context, host *adapter.Host) {
	for {
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		host.Check(c)
		if err := host.Refresh(c); err != nil {
			log.Printf("refresh: %v", err)
		}
		cancel()
		if err := host.Save(); err != nil {
			log.Printf("state: %v", err)
		}
		select {
		case <-ctx.Done():
			host.Save()
			return
		case <-time.After(30 * time.Second):
		}
	}
}

func home(rel string) string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, rel)
}
