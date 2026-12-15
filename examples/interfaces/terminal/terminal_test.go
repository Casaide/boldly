// Package terminal tests boldly.sh against a real boldly serve.
package terminal

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/casaide/boldly/examples/interfaces/internal/served"
)

// The script looks, tries, saves a row as a new action, and that action runs.
func TestScript(t *testing.T) {
	for _, tool := range []string{"curl", "jq", "column"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("needs " + tool)
		}
	}
	url := served.Start(t, "../../..")
	sh := func(args ...string) string {
		cmd := exec.Command("./boldly.sh", args...)
		cmd.Env = append(os.Environ(), "BOLDLY_URL="+url)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	for args, want := range map[string]string{
		"look plant.list": "!  Basil",
		"try water-dry":   "would  plant.water id: basil",
		"open water-dry":  "all = plant.list › dry = list.where",
	} {
		if s := sh(strings.Fields(args)...); !strings.Contains(s, want) {
			t.Errorf("%s: missing %q in\n%s", args, want, s)
		}
	}
	line := strings.TrimSpace(sh("open", "water-dry"))
	if s := sh("save", "Water again", line); !strings.Contains(s, "saved water-again") {
		t.Fatalf("save: %s", s)
	}
	if s := sh("list"); !strings.Contains(s, "water-again") {
		t.Fatalf("the saved action isn't listed:\n%s", s)
	}
	if s := sh("run", "water-again"); !strings.Contains(s, "done") {
		t.Fatal(s)
	}
	if s := sh("try", "water-dry"); !strings.Contains(s, "nothing to hold back") {
		t.Fatalf("the saved action didn't water: %s", s)
	}
}
