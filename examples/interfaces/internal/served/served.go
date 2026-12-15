// Package served starts a real `boldly serve` on the plants example for the interfaces'
// tests, so each is tested against the same answers a device would get.
package served

import (
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Start builds boldly from the repository at root, serves the plants with their own wet
// file and routines folder, and gives its address; it stops when the test ends.
func Start(t testing.TB, root string) string {
	t.Helper()
	root, _ = filepath.Abs(root)
	dir := t.TempDir()
	bin := filepath.Join(dir, "boldly")
	if out, err := exec.Command("go", "build", "-o", bin, filepath.Join(root, "cmd", "boldly")).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	routines := filepath.Join(dir, "routines")
	os.MkdirAll(routines, 0o755)
	src, _ := os.ReadFile(filepath.Join(root, "examples", "routines", "water-dry.cue"))
	os.WriteFile(filepath.Join(routines, "water-dry.cue"), src, 0o644)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	cmd := exec.Command(bin, "-plugins", filepath.Join(root, "examples", "plugins"), "-routines", routines, "-listen", addr, "serve")
	cmd.Env = append(os.Environ(), "TMPDIR="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	url := "http://" + addr
	for range 100 {
		if res, err := http.Get(url + "/actions"); err == nil {
			res.Body.Close()
			return url
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("boldly serve didn't answer")
	return ""
}
