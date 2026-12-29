package wasm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// pack builds testdata/cat for WASI into a package folder with may.
func pack(t *testing.T, may May) *Package {
	t.Helper()
	dir := t.TempDir()
	c := exec.Command("go", "build", "-o", filepath.Join(dir, "cat.wasm"), "./testdata/cat")
	c.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	h, err := Hash(filepath.Join(dir, "cat.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	p := Package{Name: "cat", Version: "0.1.0", Commands: map[string]string{"cat": "cat.wasm"}, May: may, Hashes: map[string]string{"cat.wasm": h}}
	b, _ := json.Marshal(p)
	os.WriteFile(filepath.Join(dir, "package.json"), b, 0o644)
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRunSeesOnlyWhatItMay(t *testing.T) {
	cwd, home, other := t.TempDir(), t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(cwd, "here.txt"), []byte("here "), 0o644)
	os.WriteFile(filepath.Join(home, "home.txt"), []byte("home"), 0o644)
	os.WriteFile(filepath.Join(other, "no.txt"), []byte("no"), 0o644)
	p := pack(t, May{Files: map[string]string{".": "read", "~": "read"}})
	run := func(args ...string) (int, string) {
		var out bytes.Buffer
		code, err := Run{Package: p, Command: "cat", Args: args, Places: Places{Cwd: cwd, Home: home},
			Cache: t.TempDir(), Stdin: &bytes.Buffer{}, Stdout: &out, Stderr: &out}.Start(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}
	if code, out := run("here.txt", filepath.Join(home, "home.txt")); code != 0 || out != "here home" {
		t.Fatalf("relative and home: %d %q", code, out)
	}
	if code, _ := run(filepath.Join(other, "no.txt")); code == 0 {
		t.Fatal("read a folder its manifest doesn't name")
	}
}

func TestChangedFileRefused(t *testing.T) {
	p := pack(t, May{})
	f, _ := os.OpenFile(filepath.Join(p.Dir, "cat.wasm"), os.O_APPEND|os.O_WRONLY, 0)
	f.Write([]byte{0})
	f.Close()
	_, err := Run{Package: p, Command: "cat", Cache: t.TempDir(), Stdin: &bytes.Buffer{}, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}.Start(context.Background())
	if !errors.Is(err, ErrChanged) {
		t.Fatalf("want ErrChanged, got %v", err)
	}
}
