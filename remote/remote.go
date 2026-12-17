// Package remote lends one Boldly's plugins to another, over HTTP: the plugins live where
// they can reach what they wrap, and every Boldly that can reach them composes with them as
// if they were its own. The phone keeps its torch and lends nothing; the house lends its
// Jellyfin, its Netdata and its notes, and a routine on the phone uses all of them at once.
//
// Handler serves a host's plugins: GET plugins lists their manifests, POST run calls one
// verb, through the host, so its checks hold (params, the role a verb needs, a source that is
// away). Who is asking is the serving side's to say, from its own gate around Handler;
// nothing in the request says who.
//
// Funcs are those plugins on the borrowing side: in-process plugins (plugin.Runner.Funcs)
// with the lender's manifests, each verb a POST to it. While the lender can't be reached its
// verbs are away (plugin.ErrUnavailable), not gone: the manifests it gave last are kept.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
)

// Plugin is one lent plugin: its name and its manifest as it printed it.
type Plugin struct {
	Name     string `json:"name"`
	Manifest string `json:"manifest"`
}

// Job is one verb to run: the plugin's own verb name, as in its manifest.
type Job struct {
	Plugin string         `json:"plugin"`
	Verb   string         `json:"verb"`
	Params map[string]any `json:"params"`
}

// maxBody caps a job and an answer, as plugin output is capped.
const maxBody = 4 << 20

// Handler serves h's plugins: GET plugins and POST run, relative to where it is mounted
// (with http.StripPrefix). Errors are plain text: 503 a source that is away, 403 a verb the
// asker may not call, 404 a verb h doesn't have, 422 anything else the verb said.
func Handler(h *adapter.Host) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /plugins", func(w http.ResponseWriter, r *http.Request) {
		ms, err := h.Plugins(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out := make([]Plugin, 0, len(ms))
		for _, m := range ms {
			out = append(out, Plugin{Name: m.Name, Manifest: string(m.Source)})
		}
		answer(w, out)
	})
	mux.HandleFunc("POST /run", func(w http.ResponseWriter, r *http.Request) {
		var j Job
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&j); err != nil {
			http.Error(w, "the job is not JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		id, ok := verbOf(h, j.Plugin, j.Verb)
		if !ok {
			http.Error(w, fmt.Sprintf("no verb %s in plugin %s", j.Verb, j.Plugin), http.StatusNotFound)
			return
		}
		res, err := h.Call(r.Context(), id, j.Params)
		switch {
		case errors.Is(err, plugin.ErrUnavailable):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case errors.Is(err, adapter.ErrForbidden):
			http.Error(w, err.Error(), http.StatusForbidden)
		case err != nil:
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		default:
			answer(w, res)
		}
	})
	return mux
}

// verbOf is the catalog's name for a plugin's own verb.
func verbOf(h *adapter.Host, name, verb string) (string, bool) {
	cat := h.Catalog()
	for _, id := range cat.Verbs() {
		if o, ok := cat.Owner(id); ok && o.Adapter == name && o.Verb == verb {
			return id, true
		}
	}
	return "", false
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// From is a Boldly to borrow plugins from.
type From struct {
	// URL is where its Handler is mounted, e.g. https://home.example.ts.net/boldly/.
	URL string
	// Client asks it; http.DefaultClient when nil. Its own timeout, if any, bounds each ask.
	Client *http.Client
	// Keep is a file to keep the manifests in, so its plugins are known (and away) when the
	// next start can't reach it; "" keeps none.
	Keep string
	// Skip leaves out plugins by name, e.g. those this side has of its own.
	Skip func(name string) bool
}

// Funcs are f's plugins as in-process plugins. When f can't be reached the manifests kept
// last are used, and the error says it could not be asked; with none kept there are none.
func Funcs(ctx context.Context, f From) (map[string]plugin.Func, error) {
	base, err := url.Parse(f.URL)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(base.Path, "/") {
		base.Path += "/"
	}
	c := f.Client
	if c == nil {
		c = http.DefaultClient
	}
	ps, err := list(ctx, c, base)
	if err == nil && f.Keep != "" {
		if b, merr := json.Marshal(ps); merr == nil {
			if werr := keep(f.Keep, b); werr != nil {
				err = fmt.Errorf("keeping %s's plugins: %w", base.Host, werr)
			}
		}
	}
	if ps == nil && f.Keep != "" {
		if b, rerr := os.ReadFile(f.Keep); rerr == nil {
			json.Unmarshal(b, &ps)
		}
	}
	out := map[string]plugin.Func{}
	for _, p := range ps {
		if f.Skip != nil && f.Skip(p.Name) {
			continue
		}
		out[p.Name] = lent(c, base, p)
	}
	return out, err
}

// list asks for the lender's plugins.
func list(ctx context.Context, c *http.Client, base *url.URL) ([]Plugin, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", base.JoinPath("plugins").String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", plugin.ErrUnavailable, base.Host, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s lends no plugins: %s %s", base.Host, res.Status, strings.TrimSpace(string(body)))
	}
	var ps []Plugin
	if err := json.Unmarshal(body, &ps); err != nil {
		return nil, fmt.Errorf("%s: plugins: %w", base.Host, err)
	}
	return ps, nil
}

// keep writes b to path whole, or not at all.
func keep(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// lent is one lent plugin: its manifest from the list, each job a POST run.
func lent(c *http.Client, base *url.URL, p Plugin) plugin.Func {
	run := base.JoinPath("run").String()
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return []byte(p.Manifest), nil
		}
		var j Job
		if err := json.Unmarshal(stdin, &j); err != nil {
			return nil, err
		}
		j.Plugin = p.Name // who asks is the lender's to say: the job's person stays here
		body, _ := json.Marshal(j)
		req, err := http.NewRequestWithContext(ctx, "POST", run, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		start := time.Now()
		res, err := c.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: %s didn't answer after %s", plugin.ErrUnavailable, base.Host, time.Since(start).Round(time.Millisecond))
		}
		defer res.Body.Close()
		out, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", plugin.ErrUnavailable, base.Host, err)
		}
		msg := strings.TrimSpace(string(out))
		switch {
		case res.StatusCode == http.StatusOK:
			return out, nil
		case res.StatusCode == http.StatusServiceUnavailable, res.StatusCode == http.StatusBadGateway, res.StatusCode == http.StatusGatewayTimeout:
			return nil, fmt.Errorf("%w: %s", plugin.ErrUnavailable, msg)
		default:
			return nil, errors.New(msg)
		}
	}
}
