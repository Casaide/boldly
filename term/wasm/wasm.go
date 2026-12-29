// Package wasm runs Boldly Terminal's packages: WebAssembly programs (WASI
// preview 1) with a manifest that says what each may touch.
//
// A package is a folder. package.cue is what people and Claude write;
// the build checks it and writes package.json beside it, with the hash of
// every .wasm file, and that is what this package reads on the phone.
//
//	rg/
//	  package.cue   name, version, commands, may
//	  package.json  the same, checked, with hashes
//	  rg.wasm
//
// Nothing a package brings is ever run by Android: wazero compiles it into
// memory, and it sees only the folders its manifest names.
package wasm

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// Schema is #Package, what package.cue is checked against.
//
//go:embed schema.cue
var Schema string

// Package is one package's checked manifest.
type Package struct {
	Name     string            `json:"name"`
	Version  string            `json:"version"`
	Summary  string            `json:"summary"`
	Source   string            `json:"source"`
	Licence  string            `json:"licence"`
	Commands map[string]string `json:"commands"` // command -> .wasm file in the folder
	May      May               `json:"may"`
	Env      map[string]string `json:"env"`      // set for every run
	Cant     []string          `json:"cant"`     // what it can't do, said plainly in pkg
	Hashes   map[string]string `json:"hashes"`   // .wasm file -> "sha256:<hex>"
	Sizes    map[string]int64  `json:"sizes"`    // .wasm file -> bytes
	Download map[string]string `json:"download"` // .wasm file -> https URL, for files not in the app
	Dir      string            `json:"-"`
}

// May is what a package may touch. Files maps a place to "read" or "write":
// "." is the folder you're in, "~" your home, "phone" the phone's shared storage.
type May struct {
	Files map[string]string `json:"files"`
	Net   []string          `json:"net"`
}

// Load reads one package folder.
func Load(dir string) (*Package, error) {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, err
	}
	p := &Package{Dir: dir}
	if err := json.Unmarshal(b, p); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return p, nil
}

// All reads every package under root, in name order.
func All(root string) ([]*Package, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var ps []*Package
	for _, e := range ents {
		if p, err := Load(filepath.Join(root, e.Name())); err == nil {
			ps = append(ps, p)
		}
	}
	return ps, nil
}

// Find returns the package that offers a command.
func Find(root, command string) (*Package, error) {
	ps, err := All(root)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if _, ok := p.Commands[command]; ok {
			return p, nil
		}
	}
	return nil, fmt.Errorf("no package offers %s", command)
}

// Places are where the names in May.Files are on this phone.
type Places struct {
	Cwd, Home, Phone string
}

// Run is one command's run.
type Run struct {
	Package *Package
	Command string
	Args    []string
	Env     []string
	Places  Places
	Cache   string // compiled code is kept here, so only the first start is slow
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
}

// ErrChanged means a .wasm file no longer matches the hash in its manifest.
var ErrChanged = errors.New("package file changed since it was checked")

// ErrNotHere means the package is known but its files aren't downloaded yet.
var ErrNotHere = errors.New("not on this phone yet")

// Here says whether every file the package needs is on the phone.
func (p *Package) Here() bool {
	for _, f := range p.Commands {
		if _, err := os.Stat(filepath.Join(p.Dir, f)); err != nil {
			return false
		}
	}
	return true
}

// Missing is how many bytes still have to be downloaded.
func (p *Package) Missing() (n int64) {
	seen := map[string]bool{}
	for _, f := range p.Commands {
		if _, err := os.Stat(filepath.Join(p.Dir, f)); err != nil && !seen[f] {
			seen[f] = true
			n += p.Sizes[f]
		}
	}
	return n
}

// Start runs the command and returns its exit code. It doesn't watch ctx while
// the program runs: that check costs about 4 times the speed in wazero, so a
// command runs in its own process and Ctrl-C ends the process (see pkg).
func (r Run) Start(ctx context.Context) (int, error) {
	rt, mod, err := r.compile(ctx)
	if err != nil {
		return 1, err
	}
	defer rt.Close(context.Background())
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	mc := wazero.NewModuleConfig().WithName("").
		WithArgs(append([]string{r.Command}, r.Args...)...).
		WithStdin(r.Stdin).WithStdout(r.Stdout).WithStderr(r.Stderr).
		WithSysWalltime().WithSysNanotime().WithRandSource(crand.Reader).
		WithFSConfig(r.mounts())
	for _, kv := range r.Env {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "PWD" {
			mc = mc.WithEnv(k, v)
		}
	}
	for k, v := range r.Package.Env {
		mc = mc.WithEnv(k, v)
	}
	if _, ok := r.Package.May.Files["."]; ok {
		mc = mc.WithEnv("PWD", "/") // the folder you're in is the root it sees (Go reads PWD)
	}
	_, err = rt.InstantiateModule(experimental.WithMemoryAllocator(ctx, mmapped), mod, mc)
	var exit *sys.ExitError
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &exit):
		return int(exit.ExitCode()), nil
	}
	return 1, err
}

// Prepare compiles the command into the cache without running it.
func (r Run) Prepare(ctx context.Context) error {
	rt, _, err := r.compile(ctx)
	if err == nil {
		rt.Close(ctx)
	}
	return err
}

// Prepared says whether the command is already compiled in the cache, so
// starting it is quick.
func (r Run) Prepared() bool {
	_, err := os.Stat(r.mark("prepared"))
	return err == nil
}

// compile checks the file, then compiles it on every core, or loads it from
// the cache. One compile per file at a time: a second waits, then loads.
func (r Run) compile(ctx context.Context) (wazero.Runtime, wazero.CompiledModule, error) {
	file := r.Package.Commands[r.Command]
	path := filepath.Join(r.Package.Dir, file)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrNotHere
	}
	if err := r.check(path, r.Package.Hashes[file]); err != nil {
		return nil, nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	cfg := wazero.NewRuntimeConfigCompiler()
	if r.Cache != "" {
		c, err := wazero.NewCompilationCacheWithDir(r.Cache)
		if err != nil {
			return nil, nil, err
		}
		cfg = cfg.WithCompilationCache(c)
		unlock := lock(r.mark("locks"))
		defer unlock()
	}
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	mod, err := rt.CompileModule(experimental.WithCompilationWorkers(ctx, runtime.NumCPU()), b)
	if err != nil {
		rt.Close(ctx)
		return nil, nil, err
	}
	if r.Cache != "" && !r.Prepared() {
		os.MkdirAll(filepath.Dir(r.mark("prepared")), 0o700)
		os.WriteFile(r.mark("prepared"), nil, 0o600)
	}
	return rt, mod, nil
}

// mark is a file in the cache named for the command's .wasm hash.
func (r Run) mark(kind string) string {
	h := strings.TrimPrefix(r.Package.Hashes[r.Package.Commands[r.Command]], "sha256:")
	return filepath.Join(r.Cache, kind, h)
}

// mounts gives the program only the places its manifest names. The folder
// you're in is the root WASI resolves relative paths against; home and the
// phone's storage keep their real paths, so absolute paths work as typed.
func (r Run) mounts() wazero.FSConfig {
	fs := wazero.NewFSConfig()
	add := func(host, guest, mode string) {
		if host == "" {
			return
		}
		if _, err := os.Stat(host); err != nil {
			return
		}
		if mode == "write" {
			fs = fs.WithDirMount(host, guest)
		} else {
			fs = fs.WithReadOnlyDirMount(host, guest)
		}
	}
	for _, place := range []string{".", "~", "phone"} { // "." first: some read the first as their folder
		mode, ok := r.Package.May.Files[place]
		if !ok {
			continue
		}
		switch place {
		case ".":
			add(r.Places.Cwd, "/", mode)
		case "~":
			add(r.Places.Home, r.Places.Home, mode)
		case "phone":
			add(r.Places.Phone, r.Places.Phone, mode)
		}
	}
	return fs
}

// check compares a file with its manifest hash once, then remembers the
// file's size and time beside the cache, so later starts don't read it twice.
func (r Run) check(path, want string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	seen := filepath.Join(r.Cache, "checked", strings.TrimPrefix(want, "sha256:"))
	mark := fmt.Sprintf("%d %d", st.Size(), st.ModTime().UnixNano())
	if b, err := os.ReadFile(seen); err == nil && string(b) == mark {
		return nil
	}
	got, err := Hash(path)
	if err != nil {
		return err
	}
	if want == "" || got != want {
		return fmt.Errorf("%s: %w", filepath.Base(path), ErrChanged)
	}
	if r.Cache != "" {
		os.MkdirAll(filepath.Dir(seen), 0o700)
		os.WriteFile(seen, []byte(mark), 0o600)
	}
	return nil
}

// Hash is a file's "sha256:<hex>".
func Hash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
