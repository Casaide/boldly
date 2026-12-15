package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/casaide/boldly/person"
)

const echo = `#!/bin/sh
if [ "$1" = manifest ]; then echo '{"name":"echo","version":"1","verbs":{"say":{"params":{},"tier":"read"},"sleep":{"params":{},"tier":"read"}}}'; exit 0; fi
job=$(cat)
case "$job" in
  *'"sleep"'*) sleep 30 ;;
esac
printf '{"job":%s,"env":"%s"}' "$job" "$BOLDLY_TEST"
`

func runner(t *testing.T) *Runner {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "echo"), []byte(echo), 0o755)
	os.WriteFile(filepath.Join(dir, "plain"), []byte("#!/bin/sh\n"), 0o644)
	outside := filepath.Join(t.TempDir(), "evil")
	os.WriteFile(outside, []byte(echo), 0o755)
	os.Symlink(outside, filepath.Join(dir, "link"))
	return &Runner{Dir: dir, Env: map[string]string{"BOLDLY_TEST": "x"}, Timeout: 10 * time.Second} // generous: macOS scans a new executable on its first run
}

func TestRun(t *testing.T) {
	r := runner(t)
	out, err := r.Run(context.Background(), "echo", "say", map[string]string{"text": "$(rm -rf /); `id`"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"job":{"params":{"text":"$(rm -rf /); ` + "`id`" + `"},"verb":"say"},"env":"x"}`; string(out) != want {
		t.Errorf("out = %s\nwant  %s", out, want)
	}
}

// A plugin that acts as the person gets who is asking with each job, and its own account
// for them; one that doesn't, gets nobody.
func TestPerson(t *testing.T) {
	r := runner(t)
	os.WriteFile(filepath.Join(r.Dir, "mine"), []byte(strings.Replace(echo, `"version":"1",`, `"version":"1","person":true,`, 1)), 0o755)
	ctx := person.With(context.Background(), person.Person{ID: "mum", Name: "Mum", Role: person.Member, Accounts: map[string]string{"mine": "u7", "echo": "x"}})
	out, err := r.Run(ctx, "mine", "say", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"person":{"account":"u7","id":"mum","name":"Mum","role":"member"}`) {
		t.Errorf("out = %s", out)
	}
	if out, _ := r.Run(ctx, "echo", "say", nil); strings.Contains(string(out), "person") {
		t.Errorf("echo got the person: %s", out)
	}
}

// A plugin that declares accounts trades a login for a token, through stdin only.
func TestLink(t *testing.T) {
	r := runner(t)
	const linker = `#!/bin/sh
if [ "$1" = manifest ]; then echo '{"name":"car","version":"1.0.0","accounts":{"car":{"kind":"password","title":"Car"}},"verbs":{}}'; exit 0; fi
job=$(cat)
case "$job" in
  *'"password":"right"'*) echo '{"id":"u1","name":"Ana","token":"t1"}' ;;
  *) echo nope >&2; exit 1 ;;
esac
`
	os.WriteFile(filepath.Join(r.Dir, "car"), []byte(linker), 0o755)
	l, err := r.Link(context.Background(), "car", "ana", "right")
	if err != nil || l != (person.Link{ID: "u1", Name: "Ana", Token: "t1"}) {
		t.Fatalf("link = %+v, %v", l, err)
	}
	if _, err := r.Link(context.Background(), "car", "ana", "wrong"); !errors.Is(err, person.ErrLogin) {
		t.Errorf("wrong password = %v", err)
	}
	if _, err := r.Link(context.Background(), "echo", "ana", "right"); !errors.Is(err, ErrUnknown) {
		t.Errorf("echo links = %v", err)
	}
}

func TestRefuses(t *testing.T) {
	r := runner(t)
	ctx := context.Background()
	for _, c := range []struct{ name, verb string }{
		{"../echo", "say"}, {"echo;id", "say"}, {"echo", "nope"}, {"echo", "../say"}, {"missing", "say"},
	} {
		if _, err := r.Run(ctx, c.name, c.verb, nil); !errors.Is(err, ErrUnknown) {
			t.Errorf("Run(%q, %q) = %v, want ErrUnknown", c.name, c.verb, err)
		}
	}
	if _, err := r.Run(ctx, "plain", "say", nil); err == nil || !strings.Contains(err.Error(), "not an executable") {
		t.Errorf("non-executable = %v", err)
	}
	if _, err := r.Run(ctx, "link", "say", nil); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("link out of dir = %v", err)
	}
	start := time.Now()
	if _, err := r.Run(ctx, "echo", "sleep", nil); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("slow plugin = %v", err)
	}
	if time.Since(start) > r.Timeout+3*time.Second {
		t.Errorf("timeout took %s", time.Since(start))
	}
}

func TestRelativeDir(t *testing.T) {
	r := runner(t)
	t.Chdir(filepath.Dir(r.Dir))
	r.Dir = filepath.Base(r.Dir)
	if _, err := r.Run(context.Background(), "echo", "say", nil); err != nil {
		t.Errorf("relative dir: %v", err)
	}
}

func TestList(t *testing.T) {
	ms, err := runner(t).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Only executables inside the directory count: not "plain", not the link out.
	if len(ms) != 1 || ms[0].Name != "echo" || ms[0].Verbs["say"].Tier != "read" {
		t.Errorf("list = %+v", ms)
	}
}

// A plugin may print its manifest in CUE, with constraints and dotted verbs; the runner keeps
// the source for the catalog and routes by the verb names.
func TestCUEManifest(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = manifest ]; then cat <<'EOF'\n" + `name: "cal"
version: "0.1.0"
// Events today.
verbs: "event.list": {tier: "read", params: {from?: string, limit?: int & <=50}}
` + "EOF\nexit 0; fi\ncat >/dev/null; echo '{\"events\":[]}'\n"
	os.WriteFile(filepath.Join(dir, "cal"), []byte(script), 0o755)
	r := &Runner{Dir: dir, Timeout: 10 * time.Second}
	m, err := r.Manifest(context.Background(), "cal")
	if err != nil {
		t.Fatal(err)
	}
	if v := m.Verbs["event.list"]; v.Tier != "read" || strings.Join(v.Params, " ") != "from limit" || !strings.Contains(string(m.Source), "<=50") {
		t.Fatalf("manifest %+v", m)
	}
	if out, err := r.Run(context.Background(), "cal", "event.list", nil); err != nil || string(out) != `{"events":[]}`+"\n" {
		t.Fatalf("run %q %v", out, err)
	}
}

// An in-process plugin speaks the same contract as an executable: the manifest, a job on
// stdin, JSON out; and it is listed with the plugins in Dir, or alone without one.
func TestFunc(t *testing.T) {
	var got []byte
	fn := func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return []byte(`{"name":"phone","version":"1.0.0","verbs":{"buzz":{"params":{},"tier":"act"},"wifi.scan":{"params":{},"tier":"read"}}}`), nil
		}
		got = stdin
		if strings.Contains(string(stdin), "wifi.scan") {
			return nil, fmt.Errorf("%w: Wi-Fi is off", ErrUnavailable)
		}
		return []byte(`{"ok":true}`), nil
	}
	for _, r := range []*Runner{{Funcs: map[string]Func{"phone": fn}}, func() *Runner { r := runner(t); r.Funcs = map[string]Func{"phone": fn}; return r }()} {
		ms, err := r.List(context.Background())
		if err != nil || !slices.ContainsFunc(ms, func(m Manifest) bool { return m.Name == "phone" }) {
			t.Fatalf("list = %v, %v", ms, err)
		}
		out, err := r.Run(context.Background(), "phone", "buzz", map[string]int{"ms": 50})
		if err != nil || string(out) != `{"ok":true}` || string(got) != `{"params":{"ms":50},"verb":"buzz"}` {
			t.Errorf("run = %s, %v; job %s", out, err, got)
		}
		if _, err := r.Run(context.Background(), "phone", "wifi.scan", nil); !errors.Is(err, ErrUnavailable) {
			t.Errorf("unavailable = %v", err)
		}
		if _, err := r.Run(context.Background(), "phone", "nope", nil); !errors.Is(err, ErrUnknown) {
			t.Errorf("unknown verb = %v", err)
		}
	}
}
