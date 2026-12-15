package ui

import (
	"strings"

	"github.com/casaide/boldly/view"
)

// ExportBay is a list as plain text, to copy out or share: Markdown, so it pastes anywhere
// and back into a note.
type ExportBay struct {
	Title string
	Text  string
	Back  string // the list itself
}

// exportMax is the most rows a paged source is asked for when its list is copied out.
const exportMax = 10000

// exportURL is where the list at here is plain text.
func exportURL(here Location) string {
	u := here.URL()
	if strings.Contains(u, "?") {
		return u + "&as=text"
	}
	return u + "?as=text"
}

// exportText is a list or checklist as Markdown lines; false for any other view.
func exportText(v view.View) (string, bool) {
	var b strings.Builder
	switch {
	case v.Kind == view.KindList && v.List != nil && len(v.List.Items) > 0:
		for _, it := range v.List.Items {
			b.WriteString("- ")
			if it.Check != nil {
				if it.Check.On {
					b.WriteString("[x] ")
				} else {
					b.WriteString("[ ] ")
				}
			}
			b.WriteString(line(it.Label, it.Sub, it.Value))
		}
	case v.Kind == view.KindTasks && v.Tasks != nil && len(v.Tasks.Items) > 0:
		group := ""
		for _, t := range v.Tasks.Items {
			if t.Group != group {
				group = t.Group
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				b.WriteString("## " + group + "\n\n")
			}
			if t.Done {
				b.WriteString("- [x] ")
			} else {
				b.WriteString("- [ ] ")
			}
			b.WriteString(line(t.Label, t.Sub, ""))
		}
	default:
		return "", false
	}
	return b.String(), true
}

// line is one row's words on one line: its label, then what else it says.
func line(label string, more ...string) string {
	parts := []string{oneLine(label)}
	for _, m := range more {
		if m = oneLine(m); m != "" {
			parts = append(parts, m)
		}
	}
	return strings.Join(parts, " · ") + "\n"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
