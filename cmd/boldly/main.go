// Command boldly is Boldly without a screen: every action its plugins and routines offer,
// opened into its steps, tried with the acts held back, run, and saved from a row of others.
// It answers in words on a terminal, and in JSON with -json or over HTTP, for whatever draws it.
//
//	boldly list [SOURCE]                every action (a source's verbs, and every routine)
//	boldly open NAME                    what an action is made of
//	boldly try NAME ['{"arg": 1}']      run the reads, hold the acts back, say what they'd do
//	boldly run NAME ['{"arg": 1}']      do it
//	boldly look NAME ['{"arg": 1}']     run a read and draw it as rows, each with its acts
//	boldly save TITLE LINE              keep a row of actions as a new one
//	boldly serve                        the same over HTTP, at -listen (and -files at /)
//
// Plugins are executables in -plugins, the folder sub reads too; routines are .cue files in
// -routines, laid over the ones the plugins bring.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/casaide/subroutine/std"

	"github.com/casaide/boldly/act"
	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/demo"
	"github.com/casaide/boldly/plugin"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "boldly:", err)
		os.Exit(1)
	}
}

const usage = "usage: boldly [flags] list [SOURCE] | open NAME | try NAME [ARGS] | run NAME [ARGS] | look NAME [ARGS] | save TITLE LINE | serve"

func run(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("boldly", flag.ContinueOnError)
	plugins := fs.String("plugins", cmp.Or(os.Getenv("SUBROUTINE_PLUGINS"), home(".local/share/subroutine/plugins")), "folder of plugin executables, shared with sub (or SUBROUTINE_PLUGINS)")
	routines := fs.String("routines", cmp.Or(os.Getenv("BOLDLY_ROUTINES"), home(".config/boldly/routines")), "folder of routine .cue files; save writes here (or BOLDLY_ROUTINES)")
	listen := fs.String("listen", cmp.Or(os.Getenv("BOLDLY_LISTEN"), "127.0.0.1:8787"), "address serve answers on (or BOLDLY_LISTEN)")
	withDemo := fs.Bool("demo", false, "add the demo plugins: a made-up film library, notes, a machine and a radio")
	asJSON := fs.Bool("json", false, "answer in JSON, as serve does")
	files := fs.String("files", "", "serve also serves this folder at /: an interface of your own, such as examples/interfaces/web")
	var proxies []string
	fs.Func("proxy", "serve also passes PREFIX=URL on, e.g. /stream/=http://127.0.0.1:8788 for what a plugin serves besides its verbs (repeat for more)", func(v string) error {
		if p, u, ok := strings.Cut(v, "="); !ok || !strings.HasPrefix(p, "/") || u == "" {
			return fmt.Errorf("want PREFIX=URL, got %q", v)
		}
		proxies = append(proxies, v)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return errors.New(usage)
	}
	e, err := engine(ctx, *plugins, *routines, *withDemo)
	if err != nil {
		return err
	}
	argsAt := func(i int) (map[string]any, error) {
		if len(rest) <= i {
			return nil, nil
		}
		var m map[string]any
		return m, json.Unmarshal([]byte(rest[i]), &m)
	}
	var v any
	switch cmd := rest[0]; {
	case cmd == "list" && len(rest) <= 2:
		var all []act.Action
		all, err = e.List()
		if len(rest) == 2 {
			all = only(all, rest[1])
		}
		v = all
	case cmd == "open" && len(rest) == 2:
		v, err = e.Open(rest[1])
	case (cmd == "try" || cmd == "run" || cmd == "look") && len(rest) >= 2:
		a, aerr := argsAt(2)
		if aerr != nil {
			return fmt.Errorf("args: %w", aerr)
		}
		switch cmd {
		case "try":
			v, err = e.Try(ctx, rest[1], a)
		case "run":
			v, err = e.Run(ctx, rest[1], a)
		default:
			v, err = e.Look(ctx, rest[1], a)
		}
	case cmd == "save" && len(rest) == 3:
		v, err = e.Save(rest[1], rest[2])
	case cmd == "serve":
		h := handler(e)
		if *files != "" || len(proxies) > 0 {
			mux := http.NewServeMux()
			mux.Handle("/actions", h)
			mux.Handle("/actions/", h)
			if *files != "" {
				mux.Handle("/", http.FileServer(http.Dir(*files)))
			}
			for _, v := range proxies {
				prefix, to, _ := strings.Cut(v, "=")
				u, err := url.Parse(to)
				if err != nil {
					return fmt.Errorf("proxy %s: %w", prefix, err)
				}
				mux.Handle(prefix, httputil.NewSingleHostReverseProxy(u))
			}
			h = mux
		}
		srv := &http.Server{Addr: *listen, Handler: h}
		go func() { <-ctx.Done(); srv.Close() }()
		log.Printf("boldly answering at http://%s/actions", *listen)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	if !*asJSON {
		return say(out, e, v, os.Getenv("FORCE_COLOR") != "" || terminal(out))
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// engine is Boldly over the plugins in dir, Subroutine's own, and the demo's if asked.
func engine(ctx context.Context, plugins, routines string, withDemo bool) (*act.Engine, error) {
	runner := &plugin.Runner{Dir: plugins, Funcs: map[string]plugin.Func{}}
	if withDemo {
		for name, fn := range demo.New().Plugins() {
			runner.Funcs[name] = fn
		}
	}
	for name, fn := range std.Plugins() {
		runner.Funcs[name] = fn
	}
	for name, fn := range std.Effects(std.Real()) {
		runner.Funcs[name] = fn
	}
	host, err := adapter.New(ctx, runner)
	if err != nil {
		return nil, err
	}
	return &act.Engine{Host: host, Dirs: []string{routines}}, nil
}

// handler answers the same as the command line, in JSON:
//
//	GET  /actions              list
//	GET  /actions/NAME         open
//	POST /actions/NAME/try     try, with the args as the body
//	POST /actions/NAME/run     run, with the args as the body
//	POST /actions/NAME/look    look, with the args as the body
//	POST /actions              save, the body {"title": …, "line": …}
//	GET  /compose/examples     rows to start from, each with the "at" to compose it
//	POST /compose              compose a row a press at a time: {"at": …, "press": {"op": …}}
func handler(e *act.Engine) http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any, err error) {
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			code := http.StatusUnprocessableEntity
			if errors.Is(err, act.ErrUnknown) {
				code = http.StatusNotFound
			}
			w.WriteHeader(code)
			v = map[string]string{"error": err.Error()}
		}
		json.NewEncoder(w).Encode(v)
	}
	body := func(r *http.Request, v any) error {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil || len(b) == 0 {
			return err
		}
		return json.Unmarshal(b, v)
	}
	mux.HandleFunc("GET /actions", func(w http.ResponseWriter, r *http.Request) {
		v, err := e.List()
		reply(w, v, err)
	})
	mux.HandleFunc("GET /actions/{name}", func(w http.ResponseWriter, r *http.Request) {
		v, err := e.Open(r.PathValue("name"))
		reply(w, v, err)
	})
	mux.HandleFunc("POST /actions/{name}/{how}", func(w http.ResponseWriter, r *http.Request) {
		var args map[string]any
		if err := body(r, &args); err != nil {
			reply(w, nil, err)
			return
		}
		switch r.PathValue("how") {
		case "try":
			v, err := e.Try(r.Context(), r.PathValue("name"), args)
			reply(w, v, err)
		case "run":
			v, err := e.Run(r.Context(), r.PathValue("name"), args)
			reply(w, map[string]any{"result": v}, err)
		case "look":
			v, err := e.Look(r.Context(), r.PathValue("name"), args)
			reply(w, v, err)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("POST /actions", func(w http.ResponseWriter, r *http.Request) {
		var s struct{ Title, Line string }
		if err := body(r, &s); err != nil {
			reply(w, nil, err)
			return
		}
		v, err := e.Save(s.Title, s.Line)
		reply(w, v, err)
	})
	// A row put together a press at a time: send where the composer is, and a press or
	// none; back comes where it is now, what it reads as and what fits. Run and save take
	// the row as it is.
	mux.HandleFunc("GET /compose/examples", func(w http.ResponseWriter, r *http.Request) {
		reply(w, e.Examples(), nil)
	})
	mux.HandleFunc("POST /compose", func(w http.ResponseWriter, r *http.Request) {
		var s struct {
			At    act.At     `json:"at"`
			Press *act.Press `json:"press"`
		}
		if err := body(r, &s); err != nil {
			reply(w, nil, err)
			return
		}
		at := s.At
		if s.Press != nil {
			var err error
			switch s.Press.Op {
			case "run":
				v, err := e.RunDraft(r.Context(), at)
				reply(w, map[string]any{"result": v}, err)
				return
			case "save":
				v, err := e.SaveDraft(at)
				reply(w, v, err)
				return
			}
			if at, err = e.Press(r.Context(), at, *s.Press); err != nil {
				reply(w, nil, err)
				return
			}
		}
		reply(w, e.Compose(r.Context(), at), nil)
	})
	return mux
}

func home(p string) string {
	h, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(h, p)
}
