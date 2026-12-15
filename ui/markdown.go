package ui

import (
	"bytes"
	"html/template"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// md formats a page: GitHub tables, task lists and strikethrough. Raw HTML in the page is
// left out (goldmark's default), so a page can't put a script on the screen.
var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

// wikiLink is SilverBullet's [[Page]] or [[Page|label]].
var wikiLink = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)

// pageHTML formats a page's Markdown for the bay. A first heading that only repeats the
// title goes (the header says it); [[links]] open the page they name in Boldly, through link.
func pageHTML(text, title string, link func(page string) string) template.HTML {
	if first, rest, _ := strings.Cut(strings.TrimLeft(text, "\n"), "\n"); strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(first, "# ")), title) && strings.HasPrefix(first, "# ") {
		text = rest
	}
	text = wikiLink.ReplaceAllStringFunc(text, func(m string) string {
		g := wikiLink.FindStringSubmatch(m)
		label := g[1]
		if g[2] != "" {
			label = g[2]
		}
		return "[" + label + "](" + link(strings.TrimSpace(g[1])) + ")"
	})
	var b bytes.Buffer
	if err := md.Convert([]byte(text), &b); err != nil {
		return template.HTML(template.HTMLEscapeString(text))
	}
	return template.HTML(b.String()) // goldmark escapes text and drops raw HTML
}
