package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPack(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x.wasm"), []byte("\x00asm"), 0o644)
	good := `name: "x", version: "1.0.0", summary: "x", source: "here", licence: "MIT"
commands: x: "x.wasm"
may: files: {".": "read"}
`
	os.WriteFile(filepath.Join(dir, "package.cue"), []byte(good), 0o644)
	if err := pack(dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "package.json"))
	if !strings.Contains(string(b), `"x.wasm": "sha256:`) {
		t.Fatalf("no hash in\n%s", b)
	}
	for _, bad := range []string{
		strings.Replace(good, `"read"`, `"everything"`, 1),
		strings.Replace(good, `{".": "read"}`, `{"/": "read"}`, 1),
		good + "may: net: [\"example.org\"]\n",
	} {
		os.WriteFile(filepath.Join(dir, "package.cue"), []byte(bad), 0o644)
		if pack(dir) == nil {
			t.Errorf("accepted:\n%s", bad)
		}
	}
}
