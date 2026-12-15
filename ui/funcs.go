package ui

import (
	"fmt"
	"html/template"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/casaide/boldly/view"
)

var funcs = template.FuncMap{
	"withItem":  withItem,
	"stepIndex": func(n int) int { return n - 1 },
	"plot":      plot,
	"inc":       func(i int) int { return i + 1 },
	"poss":      possessive,
	// grouped is a code in threes, to read and type: 091 753.
	"grouped": func(c string) string {
		if len(c) == 6 {
			return c[:3] + " " + c[3:]
		}
		return c
	},
	"dict":   dict,
	"inline": inline,
	// focusLine says what Focus does, at the end of "Why this?".
	"focusLine": func() string { return focusLine },
	// untitled is a card without its title, for when the bay heading already says it.
	"untitled": func(c *view.Card) view.Card { u := *c; u.Title = ""; return u },
	// bare is a card without its title or picture, for an item whose head shows both.
	"bare": func(c *view.Card) view.Card { u := *c; u.Title, u.Image = "", ""; return u },
}

// dict builds a map from key, value pairs, to pass several values to a template.
func dict(kv ...any) (map[string]any, error) {
	if len(kv)%2 != 0 {
		return nil, fmt.Errorf("dict: odd number of arguments")
	}
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: key %v is not a string", kv[i])
		}
		m[k] = kv[i+1]
	}
	return m, nil
}

// Plot is a chart laid out as SVG polylines in a W x H box, zero at the bottom.
type Plot struct {
	W, H  int
	Max   string
	Unit  string
	Lines []PlotLine
}

// PlotLine is one series' polyline; N numbers it for the skin's colours.
type PlotLine struct {
	Name   string
	Points string
	N      int
	Last   string
}

func plot(c *view.Chart) Plot {
	p := Plot{W: 300, H: 100, Unit: c.Unit}
	top := 0.0
	for _, l := range c.Lines {
		for _, v := range l.Values {
			top = max(top, v)
		}
	}
	if top == 0 {
		top = 1
	}
	p.Max = readable(top)
	for i, l := range c.Lines {
		n := len(l.Values)
		var pts []string
		for j, v := range l.Values {
			x := 0.0
			if n > 1 {
				x = float64(j) / float64(n-1) * float64(p.W)
			}
			y := float64(p.H) - v/top*float64(p.H)
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
		}
		pl := PlotLine{Name: l.Name, Points: strings.Join(pts, " "), N: i % 6}
		if n > 0 {
			pl.Last = readable(l.Values[n-1])
		}
		p.Lines = append(p.Lines, pl)
	}
	return p
}

// withItem adds ?item=id (or &item=id) to a location URL.
func withItem(u, id string) string {
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	return u + sep + "item=" + url.QueryEscape(id)
}

// possessive is name's, or name' when it ends in s: Kids'.
func possessive(name string) string {
	if strings.HasSuffix(name, "s") || strings.HasSuffix(name, "S") {
		return name + "'"
	}
	return name + "'s"
}

// readable is a number as a person reads it: three figures under a thousand ("5.42", "87.3",
// "512"), whole and grouped above ("6,110").
func readable(x float64) string {
	a := math.Abs(x)
	var s string
	switch {
	case a >= 1000:
		s = strconv.FormatInt(int64(math.Round(a)), 10)
		for i := len(s) - 3; i > 0; i -= 3 {
			s = s[:i] + "," + s[i:]
		}
		if x < 0 {
			s = "-" + s
		}
		return s
	case a >= 100:
		s = strconv.FormatFloat(x, 'f', 0, 64)
	case a >= 10:
		s = strconv.FormatFloat(x, 'f', 1, 64)
	default:
		s = strconv.FormatFloat(x, 'f', 2, 64)
	}
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

var (
	mdBold = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdCode = regexp.MustCompile("`([^`]+)`")
	mdWiki = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	mdLink = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
)

// inline is a label's own Markdown as it reads: bold, code, and links as their words.
func inline(s string) template.HTML {
	h := template.HTMLEscapeString(s)
	h = mdWiki.ReplaceAllStringFunc(h, func(m string) string {
		p := mdWiki.FindStringSubmatch(m)
		if p[2] != "" {
			return p[2]
		}
		return p[1]
	})
	h = mdLink.ReplaceAllString(h, "$1")
	h = mdBold.ReplaceAllString(h, "<b>$1</b>")
	h = mdCode.ReplaceAllString(h, "<code>$1</code>")
	return template.HTML(h)
}
