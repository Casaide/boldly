// Package plugin runs CLI plugins: executables in one directory that print a CUE manifest
// (JSON is CUE) for `<plugin> manifest` and otherwise read {"verb", "params"} as JSON on stdin and write one
// JSON value to stdout. It is the same contract as the sketch's /plug endpoint.
//
// Plugins are run directly, never through a shell; names and verbs are checked against a
// fixed pattern and the plugin's own manifest; each run has a time limit and capped output.
package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	sub "github.com/casaide/subroutine/plugin"

	"github.com/casaide/boldly/person"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// Manifest is what `<plugin> manifest` prints: Source is the whole of it, for the catalog
// (routine.NewCatalog) to check; the rest is read from it.
type Manifest struct {
	Name    string
	Version string
	Summary string
	Verbs   map[string]Verb
	Source  []byte
	// Person: the plugin acts as the person asking, so each job says who that is and
	// their account in this plugin.
	Person bool
	// Links: people link their own account in the plugin (accounts.<name> in the manifest),
	// through Link.
	Links bool
}

// Verb describes one verb of a plugin.
type Verb struct {
	Params []string // param names, sorted
	// "read" for verbs that change nothing, "act" otherwise.
	Tier string
}

// parseManifest reads the fields Boldly routes by; the catalog checks the rest.
func parseManifest(src []byte) (Manifest, error) {
	v := cuecontext.New().CompileBytes(src)
	if err := v.Err(); err != nil {
		return Manifest{}, err
	}
	str := func(v cue.Value, f string) string { s, _ := v.LookupPath(cue.ParsePath(f)).String(); return s }
	m := Manifest{Name: str(v, "name"), Version: str(v, "version"), Summary: str(v, "summary"), Verbs: map[string]Verb{}, Source: src}
	m.Person, _ = v.LookupPath(cue.ParsePath("person")).Bool()
	m.Links = v.LookupPath(cue.MakePath(cue.Str("accounts"), cue.Str(m.Name))).Exists()
	it, err := v.LookupPath(cue.ParsePath("verbs")).Fields()
	if err != nil {
		return Manifest{}, fmt.Errorf("verbs: %w", err)
	}
	for it.Next() {
		vb := Verb{Tier: str(it.Value(), "tier")}
		if ps, err := it.Value().LookupPath(cue.ParsePath("params")).Fields(cue.Optional(true)); err == nil {
			for ps.Next() {
				vb.Params = append(vb.Params, ps.Selector().Unquoted())
			}
		}
		slices.Sort(vb.Params)
		m.Verbs[it.Selector().Unquoted()] = vb
	}
	if !validName.MatchString(m.Name) {
		return Manifest{}, fmt.Errorf("name %q is not a plain name", m.Name)
	}
	return m, nil
}

var (
	validName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	// A verb is bare ("space") or "<entity>.<verb>" ("event.list").
	validVerb = regexp.MustCompile(`^([a-z][a-z0-9]*\.)?[a-z][a-zA-Z0-9]{0,31}$`)

	ErrUnknown = errors.New("unknown plugin or verb")
	// ErrUnavailable is a source that can't be reached now: the host or service is away,
	// not the request at fault. Exit 75 from an executable; wrapped by an in-process one.
	ErrUnavailable = sub.ErrAway // one sentinel with Subroutine's plugins: plugin.Away there is this
	// ErrChanged is a write refused because what it changes moved on since it was read.
	ErrChanged = errors.New("the page changed since it was read: reload")
)

// maxOutput caps what a plugin may print.
const maxOutput = 4 << 20

// Runner runs the plugins in Dir.
type Runner struct {
	// Dir holds the plugin executables.
	Dir string
	// Env is added to each plugin's environment, e.g. the host a plugin talks to.
	Env map[string]string
	// Timeout bounds one run; 30 seconds when zero.
	Timeout time.Duration
	// Funcs are plugins inside Boldly's own process, by name: the same contract as an
	// executable (args "manifest", or a job on stdin; JSON out), for what only the process
	// can reach, like the phone the app runs on. An error wrapping ErrUnavailable
	// is exit 75. A name here wins over a file of the same name in Dir.
	Funcs map[string]Func

	mu        sync.Mutex
	manifests map[string]Manifest
}

// Func is an in-process plugin: given args ["manifest"] it returns its manifest, otherwise
// it answers the JSON job on stdin.
type Func = sub.Func

// path resolves a plugin's executable, refusing names that are not plain and files that
// resolve outside Dir (through a link) or are not executable.
func (r *Runner) path(name string) (string, error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("plugin %q: %w", name, ErrUnknown)
	}
	dir, err := filepath.Abs(r.Dir)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return "", err
	}
	p, err := filepath.EvalSymlinks(filepath.Join(dir, name))
	if err != nil {
		return "", fmt.Errorf("plugin %q: %w", name, ErrUnknown)
	}
	if filepath.Dir(p) != dir {
		return "", fmt.Errorf("plugin %q resolves outside %s", name, r.Dir)
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("plugin %q is not an executable file", name)
	}
	return p, nil
}

// Manifest returns a plugin's manifest, asking the plugin once.
func (r *Runner) Manifest(ctx context.Context, name string) (Manifest, error) {
	r.mu.Lock()
	m, ok := r.manifests[name]
	r.mu.Unlock()
	if ok {
		return m, nil
	}
	out, err := r.exec(ctx, name, nil, "manifest")
	if err != nil {
		return Manifest{}, err
	}
	if m, err = parseManifest(out); err != nil {
		return Manifest{}, fmt.Errorf("plugin %s manifest: %w", name, err)
	}
	r.mu.Lock()
	if r.manifests == nil {
		r.manifests = map[string]Manifest{}
	}
	r.manifests[name] = m
	r.mu.Unlock()
	return m, nil
}

// List returns the manifest of every plugin: the in-process ones, then each executable in
// Dir (files that are not executables inside Dir are skipped). A Dir that can't be read
// still returns the in-process ones, with the error.
func (r *Runner) List(ctx context.Context) ([]Manifest, error) {
	var out []Manifest
	add := func(name string) error {
		m, err := r.Manifest(ctx, name)
		if err == nil {
			out = append(out, m)
		}
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(r.Funcs)) {
		if err := add(name); err != nil {
			return nil, err
		}
	}
	if r.Dir == "" {
		return out, nil
	}
	entries, err := os.ReadDir(r.Dir)
	if err != nil { // the in-process ones still run
		return out, err
	}
	for _, e := range entries {
		if _, ok := r.Funcs[e.Name()]; ok {
			continue
		}
		if _, err := r.path(e.Name()); err != nil {
			continue
		}
		if err := add(e.Name()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Run runs one verb with params and returns the plugin's JSON output.
func (r *Runner) Run(ctx context.Context, name, verb string, params any) (json.RawMessage, error) {
	m, err := r.Manifest(ctx, name)
	if err != nil {
		return nil, err
	}
	if _, ok := m.Verbs[verb]; !ok || !validVerb.MatchString(verb) {
		return nil, fmt.Errorf("plugin %s verb %q: %w", name, verb, ErrUnknown)
	}
	if params == nil {
		params = map[string]any{}
	}
	j := map[string]any{"verb": verb, "params": params}
	if p, ok := person.From(ctx); ok && m.Person {
		j["person"] = map[string]any{"id": p.ID, "name": p.Name, "role": p.Role, "account": p.Account(name)}
	}
	job, err := json.Marshal(j)
	if err != nil {
		return nil, err
	}
	out, err := r.exec(ctx, name, job)
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("plugin %s %s: output is not JSON", name, verb)
	}
	return out, nil
}

// Link asks a plugin that declares accounts to trade a person's login for their account
// and a token: the job {"verb": "link", "params": {"username", "password"}} on stdin, never
// in arguments or the environment; it answers {"id", "name", "token"}, or fails for a
// login it does not accept.
func (r *Runner) Link(ctx context.Context, name, username, password string) (person.Link, error) {
	m, err := r.Manifest(ctx, name)
	if err != nil {
		return person.Link{}, err
	}
	if !m.Links {
		return person.Link{}, fmt.Errorf("plugin %s links no accounts: %w", name, ErrUnknown)
	}
	job, err := json.Marshal(map[string]any{"verb": "link", "params": map[string]string{"username": username, "password": password}})
	if err != nil {
		return person.Link{}, err
	}
	out, err := r.exec(ctx, name, job)
	clear(job)
	if err != nil {
		return person.Link{}, person.ErrLogin
	}
	var l person.Link
	if err := json.Unmarshal(out, &l); err != nil || l.ID == "" || l.Token == "" {
		return person.Link{}, fmt.Errorf("plugin %s: unexpected answer to the login", name)
	}
	return l, nil
}

func (r *Runner) exec(ctx context.Context, name string, stdin []byte, args ...string) ([]byte, error) {
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if fn, ok := r.Funcs[name]; ok {
		return r.call(ctx, fn, name, timeout, stdin, args)
	}
	p, err := r.path(name)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, p, args...)
	cmd.Dir = filepath.Dir(p)
	cmd.Env = os.Environ()
	for k, v := range r.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout capped
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, fmt.Errorf("plugin %s timed out after %s", name, timeout)
	case stdout.over:
		return nil, fmt.Errorf("plugin %s printed more than %d bytes", name, maxOutput)
	case err != nil:
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		if msg == "" {
			msg = err.Error()
		}
		// Exit 75 (EX_TEMPFAIL): what the plugin wraps can't be reached now; try later.
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == ExitUnavailable {
			return nil, fmt.Errorf("%w: %s", ErrUnavailable, msg)
		}
		return nil, fmt.Errorf("plugin %s: %s", name, msg)
	}
	return stdout.Bytes(), nil
}

// call runs an in-process plugin under the same limits as an executable.
func (r *Runner) call(ctx context.Context, fn Func, name string, timeout time.Duration, stdin []byte, args []string) ([]byte, error) {
	out, err := fn(ctx, stdin, args...)
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, fmt.Errorf("plugin %s timed out after %s", name, timeout)
	case errors.Is(err, ErrUnavailable):
		return nil, err
	case err != nil:
		return nil, fmt.Errorf("plugin %s: %w", name, err)
	case len(out) > maxOutput:
		return nil, fmt.Errorf("plugin %s printed more than %d bytes", name, maxOutput)
	}
	return out, nil
}

// ExitUnavailable is the exit code a plugin gives when what it wraps can't be reached now
// (EX_TEMPFAIL): Boldly marks it unavailable and keeps going, rather than calling it broken.
const ExitUnavailable = 75

// capped is a buffer that stops at maxOutput.
type capped struct {
	bytes.Buffer
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.Len()+len(p) > maxOutput {
		c.over = true
		return 0, io.ErrShortWrite
	}
	return c.Buffer.Write(p)
}
