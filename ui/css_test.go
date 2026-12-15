package ui

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

//go:generate sh ../scripts/tailwind.sh

// static/boldly.css is what styles/boldly.css and the classes in the templates and Go code build
// to: rebuilt here with the pinned Tailwind binary, it comes out the same. Skipped where the
// binary hasn't been fetched yet (scripts/tailwind.sh fetches it).
func TestCSSIsFresh(t *testing.T) {
	bins, _ := filepath.Glob("../bin/tailwindcss-*")
	if len(bins) == 0 {
		t.Skip("no Tailwind binary in bin/: run scripts/tailwind.sh")
	}
	out := filepath.Join(t.TempDir(), "boldly.css")
	cmd := exec.Command(bins[len(bins)-1], "-i", "styles/boldly.css", "-o", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tailwind: %v\n%s", err, b)
	}
	want, _ := os.ReadFile(out)
	got, _ := os.ReadFile("static/boldly.css")
	if !bytes.Equal(got, want) {
		t.Error("static/boldly.css is stale: run scripts/tailwind.sh (or go generate ./ui) and commit it")
	}
}

// Rows, alerts and messages never carry a coloured side stripe: state is shown
// by tint, weight or a mark, in every look. (The banks' elbows are not rows.)
func TestNoSideStripes(t *testing.T) {
	files := []string{"styles/boldly.css", "skin/skin.css", "../skins/boldly/skin.css", "../skins/neon/skin.css", "../skins/phosphor/skin.css"}
	rule := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	banned := regexp.MustCompile(`(^|[\s,>])\.(item|alert|flash|error|press-error|borrowed|problem|notice|task)\b`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range rule.FindAllStringSubmatch(string(b), -1) {
			sel, body := strings.TrimSpace(m[1]), m[2]
			if !strings.Contains(body, "border-left") && !strings.Contains(body, "border-inline-start") {
				continue
			}
			if strings.Contains(body, "border-left: 0") || strings.Contains(body, "border-left: none") {
				continue
			}
			for _, s := range strings.Split(sel, ",") {
				if banned.MatchString(" " + strings.TrimSpace(s)) {
					t.Errorf("%s: %q has a side stripe", f, strings.TrimSpace(s))
				}
			}
		}
	}
}
