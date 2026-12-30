// Package android reads the capabilities file an Android app ships for Boldly: a plugin
// manifest written as JSON, so a launcher in Kotlin reads it with no CUE library, plus the
// few things only a phone needs (a glyph per verb, events). See docs/android.md.
//
// JSON can't carry a type, so each param is a CUE constraint in a string ("int & >=1 |
// *15"); a name ending in "?" is optional. Manifest turns that into the manifest every
// plugin prints, which the catalog checks as it checks any other.
package android

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
)

// Version is the one capabilities file format there is.
const Version = 1

// Capabilities is one app's file.
type Capabilities struct {
	// Manifest is the plugin manifest, in CUE, for the catalog.
	Manifest []byte
	// Glyphs is a word per verb for its icon ("radar"); a launcher that doesn't know the
	// word uses the app's own icon.
	Glyphs map[string]string
	// Events are what the app can say has happened, each read back through one of its
	// own read verbs.
	Events map[string]Event
}

// Event is something that happens in the app ("message.arrived"). The app only says that
// it happened; what happened is read through Read, a read verb taking an optional after
// (the last item's id seen), so the same approvals hold.
type Event struct {
	Title string `json:"title"`
	Read  string `json:"read"`
}

type file struct {
	Boldly   int               `json:"boldly"`
	Manifest json.RawMessage   `json:"manifest"`
	Glyphs   map[string]string `json:"glyphs"`
	Events   map[string]Event  `json:"events"`
}

var word = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// Parse reads a capabilities file.
func Parse(data []byte) (Capabilities, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return Capabilities{}, fmt.Errorf("not JSON: %w", err)
	}
	if f.Boldly != Version {
		return Capabilities{}, fmt.Errorf("boldly: %d, want %d", f.Boldly, Version)
	}
	if len(f.Manifest) == 0 {
		return Capabilities{}, errors.New("no manifest")
	}
	src, verbs, err := manifest(f.Manifest)
	if err != nil {
		return Capabilities{}, err
	}
	for v, g := range f.Glyphs {
		if _, ok := verbs[v]; !ok {
			return Capabilities{}, fmt.Errorf("glyph for %s, which is no verb", v)
		}
		if !word.MatchString(g) {
			return Capabilities{}, fmt.Errorf("glyph %q is not a plain word", g)
		}
	}
	for name, e := range f.Events {
		if !word.MatchString(strings.ReplaceAll(name, ".", "-")) {
			return Capabilities{}, fmt.Errorf("event %q is not a plain name", name)
		}
		if read, ok := verbs[e.Read]; !ok || !read {
			return Capabilities{}, fmt.Errorf("event %s reads %q, which is no read verb", name, e.Read)
		}
	}
	return Capabilities{Manifest: src, Glyphs: f.Glyphs, Events: f.Events}, nil
}

// manifest turns the JSON manifest into CUE, with each param's string as its constraint,
// and says each verb's name and whether it only reads.
func manifest(raw json.RawMessage) ([]byte, map[string]bool, error) {
	expr, err := parser.ParseExpr("manifest.json", []byte(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("manifest: %w", err)
	}
	root, ok := expr.(*ast.StructLit)
	if !ok {
		return nil, nil, errors.New("manifest is not an object")
	}
	verbs := map[string]bool{}
	vs, ok := field(root, "verbs").(*ast.StructLit)
	if !ok {
		return nil, nil, errors.New("manifest has no verbs")
	}
	for _, d := range vs.Elts {
		vf, ok := d.(*ast.Field)
		if !ok {
			continue
		}
		name := label(vf)
		verbs[name] = false
		v, ok := vf.Value.(*ast.StructLit)
		if !ok {
			return nil, nil, fmt.Errorf("verb %s is not an object", name)
		}
		if t, ok := field(v, "tier").(*ast.BasicLit); ok {
			verbs[name] = t.Value == `"read"`
		}
		ps, ok := field(v, "params").(*ast.StructLit)
		if !ok {
			continue // the catalog says params is missing
		}
		for _, pd := range ps.Elts {
			pf, ok := pd.(*ast.Field)
			if !ok {
				continue
			}
			lit, ok := pf.Value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return nil, nil, fmt.Errorf("%s: param %s is not a string", name, label(pf))
			}
			s, _ := strconv.Unquote(lit.Value)
			c, err := parser.ParseExpr(name, s)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: param %s: %w", name, label(pf), err)
			}
			pname, optional := strings.CutSuffix(label(pf), "?")
			pf.Label = ast.NewString(pname)
			if optional {
				pf.Constraint = token.OPTION
			}
			pf.Value = c
		}
	}
	out, err := format.Node(root)
	if err != nil {
		return nil, nil, err
	}
	return out, verbs, nil
}

func field(s *ast.StructLit, name string) ast.Expr {
	for _, d := range s.Elts {
		if f, ok := d.(*ast.Field); ok && label(f) == name {
			return f.Value
		}
	}
	return nil
}

func label(f *ast.Field) string {
	s, _, _ := ast.LabelName(f.Label)
	return s
}
