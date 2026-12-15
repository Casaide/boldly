package ui

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every theme says what matters through the same roles (docs/roles.md): which press a page
// is for, what takes something away, how bad a state is, what is live. A theme may show a
// role by colour, size or shape, but it may not leave one out, or make two roles that must
// differ look the same.
var roleTokens = []string{
	"--bg", "--fg", "--muted", "--panel", "--line",
	"--primary", "--on-primary", "--secondary", "--on-secondary", "--danger", "--on-danger",
	"--ok", "--info", "--warn", "--crit", "--live", "--current", "--busy",
}

// rolesMustDiffer are pairs a person has to tell apart at a glance.
var rolesMustDiffer = [][2]string{
	{"--primary", "--secondary"}, {"--primary", "--danger"}, {"--secondary", "--danger"},
	{"--warn", "--crit"}, {"--ok", "--crit"}, {"--ok", "--warn"},
}

func TestThemesDefineEveryRole(t *testing.T) {
	for _, th := range builtinThemes() {
		css, err := fs.ReadFile(th.FS, "skin.css")
		if err != nil {
			t.Fatalf("%s: %v", th.Name, err)
		}
		for look, vars := range themeLooks(string(css)) {
			name := th.Name + " " + look
			for _, tok := range roleTokens {
				if _, ok := vars[tok]; !ok {
					t.Errorf("%s: no %s", name, tok)
				}
			}
			col := func(tok string) (rgb, bool) {
				c, err := resolveColour(vars, tok)
				if err != nil {
					t.Errorf("%s: %s: %v", name, tok, err)
					return rgb{}, false
				}
				return c, true
			}
			// Text on its own ground: the main text AAA-ish, everything else AA.
			pairs := []struct {
				fg, bg string
				min    float64
			}{
				{"--fg", "--bg", 7}, {"--muted", "--bg", 4.5}, {"--fg", "--panel", 4.5},
				{"--on-primary", "--primary", 4.5}, {"--on-secondary", "--secondary", 4.5}, {"--on-danger", "--danger", 4.5},
				{"--ok", "--bg", 4.5}, {"--info", "--bg", 4.5}, {"--warn", "--bg", 4.5}, {"--crit", "--bg", 4.5},
				{"--live", "--bg", 4.5}, {"--current", "--bg", 3},
			}
			for _, p := range pairs {
				f, ok1 := col(p.fg)
				b, ok2 := col(p.bg)
				if ok1 && ok2 {
					if c := contrast(f, b); c < p.min {
						t.Errorf("%s: %s on %s is %.2f:1, wants %.1f:1", name, p.fg, p.bg, c, p.min)
					}
				}
			}
			for _, d := range rolesMustDiffer {
				a, ok1 := col(d[0])
				b, ok2 := col(d[1])
				if ok1 && ok2 && distance(a, b) < 60 {
					t.Errorf("%s: %s and %s look alike (%v, %v)", name, d[0], d[1], a, b)
				}
			}
		}
	}
}

// The base draws each role from its tokens, above any skin's own rules for presses, so a
// theme that only sets the tokens still shows the hierarchy.
func TestBaseDrawsEveryRole(t *testing.T) {
	b, err := os.ReadFile("styles/boldly.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	if !strings.Contains(css, "@layer theme, base, components, utilities, skin, roles;") {
		t.Error("the roles layer comes after the skin layer")
	}
	i := strings.Index(css, "@layer roles {")
	if i < 0 {
		t.Fatal("no @layer roles block")
	}
	roles := css[i:]
	for _, sel := range []string{".primary", ".danger", ".quiet", "[aria-pressed=true]", ".live"} {
		if !strings.Contains(roles, sel) {
			t.Errorf("the roles layer has no rule for %s", sel)
		}
	}
	for _, tok := range []string{"--primary-weight", "--danger-weight", "--quiet-border"} {
		if !strings.Contains(css, tok+":") {
			t.Errorf("no default for the shape token %s", tok)
		}
	}
	// Levels sit on each theme's own surfaces, so each theme colours them itself, from the
	// level tokens: an alert, a row and a readout at warn and at crit.
	for _, th := range builtinThemes() {
		b, _ := fs.ReadFile(th.FS, "skin.css")
		skin := string(b)
		for _, lvl := range []string{"warn", "crit"} {
			for _, part := range []string{".alert", ".item", ".readout"} {
				re := regexp.MustCompile(regexp.QuoteMeta(part+"."+lvl) + `[^{]*\{[^}]*var\(--` + lvl + `\)`)
				if !re.MatchString(skin) {
					t.Errorf("%s: %s.%s is not drawn in var(--%s)", th.Name, part, lvl, lvl)
				}
			}
		}
		if !strings.Contains(skin, "var(--info)") {
			t.Errorf("%s: nothing is drawn in var(--info)", th.Name)
		}
	}
}

// Markup names roles, never colours: no colour literal in a template or in Go-built markup,
// apart from the picture viewer's black (a photo is shown on black in every theme) and the QR
// code (a scanner needs dark on white).
func TestMarkupNamesRolesNotColours(t *testing.T) {
	hex := regexp.MustCompile(`#[0-9a-fA-F]{3}(?:[0-9a-fA-F]{3})?\b`)
	named := regexp.MustCompile(`\b(?:bg|text|border|fill|stroke)-(?:red|green|blue|amber|yellow|orange|purple|pink|gray|slate)-\d+`)
	allowed := func(line string) bool {
		return strings.Contains(line, "viewer") || strings.Contains(line, "vside") || strings.Contains(line, "vclose") ||
			strings.Contains(line, "qr-box") || strings.Contains(line, "theme-color")
	}
	files, _ := fs.Glob(os.DirFS("."), "templates/*.html")
	gos, _ := fs.Glob(os.DirFS("."), "*.go")
	for _, f := range append(files, gos...) {
		if strings.HasSuffix(f, "_test.go") || f == "switch.go" { // switch.go draws the QR code
			continue
		}
		b, _ := os.ReadFile(f)
		for n, line := range strings.Split(string(b), "\n") {
			if allowed(line) || strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, m := range append(hex.FindAllString(line, -1), named.FindAllString(line, -1)...) {
				if strings.HasPrefix(m, "#bay") || strings.HasPrefix(m, "#top") {
					continue
				}
				t.Errorf("%s:%d: a colour (%s) where a role belongs", f, n+1, m)
			}
		}
	}
}

// The film page's Play is the page's primary press; a button that takes something away is
// a danger press, whatever the theme makes of that.
func TestPressesCarryTheirRole(t *testing.T) {
	srv, _ := setup(t, true, Options{})
	_, body, _ := fetch(t, "GET", srv.URL+"/films/films?item=film-tide", nil, false)
	if !regexp.MustCompile(`class="press primary\b[^"]*"[^>]*>Play`).MatchString(body) &&
		!regexp.MustCompile(`class="press play-main primary\b`).MatchString(body) {
		t.Errorf("Play is not the primary press:\n%s", snippet(body, "play-row"))
	}
	_, body, _ = fetch(t, "GET", srv.URL+"/settings/alerts", nil, false)
	if !regexp.MustCompile(`<button type="submit" class="danger">Clear acks and silences`).MatchString(body) {
		t.Errorf("Clear acks and silences is not a danger press:\n%s", snippet(body, "Clear acks"))
	}
}

func snippet(body, near string) string {
	i := strings.Index(body, near)
	if i < 0 {
		return "(not on the page)"
	}
	return body[max(0, i-200):min(len(body), i+600)]
}

// themeLooks are a theme's colour tokens for each look it has: its first :root block inside
// @layer skin, and for a theme with a dark look, that overlaid with :root[data-look=dark].
func themeLooks(css string) map[string]map[string]string {
	css = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	block := func(sel string) (map[string]string, bool) {
		re := regexp.MustCompile(regexp.QuoteMeta(sel) + `\s*\{([^{}]*)\}`)
		m := re.FindStringSubmatch(css)
		if m == nil {
			return nil, false
		}
		vars := map[string]string{}
		for _, decl := range strings.Split(m[1], ";") {
			k, v, ok := strings.Cut(decl, ":")
			if k = strings.TrimSpace(k); ok && strings.HasPrefix(k, "--") {
				vars[k] = strings.TrimSpace(v)
			}
		}
		return vars, true
	}
	base, _ := block(":root")
	looks := map[string]map[string]string{"": base}
	if dark, ok := block(":root[data-look=dark]"); ok && len(dark) > 2 {
		merged := map[string]string{}
		for k, v := range base {
			merged[k] = v
		}
		for k, v := range dark {
			merged[k] = v
		}
		looks = map[string]map[string]string{"light": base, "dark": merged}
	}
	return looks
}

type rgb [3]float64

var hexColour = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// resolveColour follows var() to a hex colour.
func resolveColour(vars map[string]string, tok string) (rgb, error) {
	v, seen := vars[tok], 0
	for strings.HasPrefix(v, "var(") && seen < 10 {
		inner := strings.TrimSuffix(strings.TrimPrefix(v, "var("), ")")
		name, _, _ := strings.Cut(inner, ",")
		v, seen = vars[strings.TrimSpace(name)], seen+1
	}
	m := hexColour.FindStringSubmatch(v)
	if m == nil {
		return rgb{}, fmt.Errorf("%q is not a colour this test reads (use #rgb, #rrggbb or var())", vars[tok])
	}
	h := m[1]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	var c rgb
	for i := range 3 {
		n, _ := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		c[i] = float64(n)
	}
	return c, nil
}

func luminance(c rgb) float64 {
	var l [3]float64
	for i, v := range c {
		v /= 255
		if v <= 0.03928 {
			l[i] = v / 12.92
		} else {
			l[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

func contrast(a, b rgb) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func distance(a, b rgb) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}
