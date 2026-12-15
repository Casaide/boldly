package demo

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	hplugin "github.com/casaide/boldly/plugin"

	"github.com/casaide/subroutine/plugin"
)

// Page is one page of notes: markdown, its list lines being items and its [ ] lines tasks.
type Page struct {
	Name     string
	Text     string
	Tags     []string
	Modified time.Time
}

// Version is what a page held before a write.
type Version struct {
	ID      string    `json:"id"`
	Page    string    `json:"page"`
	At      time.Time `json:"at"`
	Size    int       `json:"size"`
	Preview string    `json:"preview"`
	// After is the page as the write that kept this version left it, so an undo can check
	// nothing changed since.
	After string `json:"after,omitempty"`
	text  string
}

func pages() map[string]*Page {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	out := map[string]*Page{}
	for _, p := range []Page{
		{Name: "Inbox", Text: "- [ ] Book the boiler service [due: 2026-12-20]\n- [ ] Return the library books\n- [x] Renew the car insurance\n"},
		{Name: "Watchlist", Text: "- [ ] The Long Tide (2019) [media: " + FilmTide + "]\n"},
		{Name: "Lists/Shopping", Text: "- Milk\n- Bread\n- Coffee\n"},
		{Name: "House", Text: "# House\n\nJobs around the house.\n\n- [ ] Clear the gutters #house\n- [ ] Bleed the radiators #house\n", Tags: []string{"house"}},
		{Name: "Ideas", Text: "# Ideas\n\nA place for half-thoughts. Nothing here is a list.\n"},
	} {
		p.Modified = at
		out[p.Name] = &p
	}
	return out
}

// Page is what the page called name holds now ("" when there is none).
func (d *Demo) Page(name string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.pages[name]; ok {
		return p.Text
	}
	return ""
}

// SetPage writes a page directly, as if someone edited it elsewhere.
func (d *Demo) SetPage(name, text string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.pages[name]; ok {
		p.Text, p.Modified = text, d.now()
		return
	}
	d.pages[name] = &Page{Name: name, Text: text, Modified: d.now()}
}

var (
	listLine = regexp.MustCompile(`^(\s*)[-*] (\[( |x|X)\] )?(.*)$`)
	attrRe   = regexp.MustCompile(`\s*\[([a-z]+): ([^\]]*)\]`)
	tagRe    = regexp.MustCompile(`(?:^|\s)#([a-z][a-z0-9-]*)`)
)

func (p *Page) lines() []string { return strings.Split(strings.TrimRight(p.Text, "\n"), "\n") }

func (p *Page) hint() string {
	task := false
	for _, l := range p.lines() {
		if m := listLine.FindStringSubmatch(l); m != nil {
			task = task || m[2] != ""
		} else if strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "#") {
			return ""
		}
	}
	// A page with no prose is a list, even before anything is on it.
	if task {
		return "checklist"
	}
	return "list"
}

func (d *Demo) note(p *Page, body bool) map[string]any {
	n := map[string]any{"id": p.Name, "provider": Notes, "title": p.Name[strings.LastIndex(p.Name, "/")+1:], "modified": p.Modified}
	if len(p.Tags) > 0 {
		n["tags"] = p.Tags
	}
	if h := p.hint(); h != "" {
		n["hint"] = h
	}
	if body {
		n["body"] = p.Text
	}
	return n
}

// write changes a page, keeping what it held as a version, and says what it keeps.
func (d *Demo) write(p *Page, text string) map[string]any {
	n := len(d.versions[p.Name]) + 1
	v := Version{ID: fmt.Sprintf("%s@%d", p.Name, n), Page: p.Name, At: d.now(), Size: len(p.Text), Preview: preview(p.Text), text: p.Text}
	d.versions[p.Name] = append(d.versions[p.Name], v)
	p.Text, p.Modified = text, d.now()
	v.After = text
	return map[string]any{"version": v}
}

// preview is what a page holds, briefly: its items' words, without headings or boxes.
func preview(s string) string {
	var parts []string
	for _, l := range strings.Split(s, "\n") {
		if m := listLine.FindStringSubmatch(l); m != nil {
			parts = append(parts, m[4])
		} else if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			parts = append(parts, l)
		}
	}
	if len(parts) == 0 {
		return "(empty)"
	}
	p := strings.Join(parts, " · ")
	if r := []rune(p); len(r) > 140 {
		p = string(r[:139]) + "…"
	}
	return p
}

func (d *Demo) page(name string) (*Page, error) {
	p, ok := d.pages[name]
	if !ok {
		return nil, fmt.Errorf("page %s: %w", name, errNotFound)
	}
	return p, nil
}

// line finds the line an item id names (page:line, counted from 1), as long as it still says was.
func (d *Demo) line(id, was string) (*Page, []string, int, error) {
	name, n, ok := strings.Cut(id, ":")
	p, err := d.page(name)
	if !ok || err != nil {
		return nil, nil, 0, fmt.Errorf("item %s: %w", id, errNotFound)
	}
	lines := p.lines()
	i := -1
	fmt.Sscan(n, &i)
	i--
	if i < 0 || i >= len(lines) || (was != "" && lines[i] != was) {
		return nil, nil, 0, hplugin.ErrChanged
	}
	return p, lines, i, nil
}

func task(p *Page, i int, l string) (map[string]any, bool) {
	m := listLine.FindStringSubmatch(l)
	if m == nil || m[2] == "" {
		return nil, false
	}
	t := map[string]any{"id": p.Name + ":" + itoa(i+1), "provider": Notes, "done": m[3] != " ", "list": p.Name}
	title := m[4]
	attrs := map[string]string{}
	for _, a := range attrRe.FindAllStringSubmatch(title, -1) {
		if a[1] == "due" {
			t["due"] = a[2]
		} else {
			attrs[a[1]] = a[2]
		}
	}
	var tags []string
	for _, tg := range tagRe.FindAllStringSubmatch(title, -1) {
		tags = append(tags, tg[1])
	}
	t["title"] = strings.TrimSpace(title)
	if len(attrs) > 0 {
		t["attrs"] = attrs
	}
	if len(tags) > 0 {
		t["tags"] = tags
	}
	return t, true
}

func (d *Demo) notes() plugin.Func {
	return plugin.New(notesCUE, d.verbs(Notes, map[string]func(json.RawMessage) (any, error){
		"task.list": func(p json.RawMessage) (any, error) {
			var in struct {
				Lists, Prefixes, Tags []string
				Done                  bool
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for _, name := range sortedKeys(d.pages) {
				pg := d.pages[name]
				byPage := (len(in.Lists) == 0 && len(in.Prefixes) == 0 && len(in.Tags) == 0) || slices.Contains(in.Lists, name) ||
					slices.ContainsFunc(in.Prefixes, func(pre string) bool { return strings.HasPrefix(name, pre) })
				for i, l := range pg.lines() {
					t, ok := task(pg, i, l)
					if !ok || t["done"].(bool) != in.Done {
						continue
					}
					tags, _ := t["tags"].([]string)
					if byPage || slices.ContainsFunc(in.Tags, func(tg string) bool { return slices.Contains(tags, tg) }) {
						out = append(out, t)
					}
				}
			}
			return map[string]any{"tasks": out}, nil
		},
		"task.create": func(p json.RawMessage) (any, error) {
			var in struct {
				Title, List, Due string
				Tags             []string
				Attrs            map[string]string
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			if in.List == "" {
				in.List = "Inbox"
			}
			pg, ok := d.pages[in.List]
			if !ok {
				pg = &Page{Name: in.List}
				d.pages[in.List] = pg
			}
			l := "- [ ] " + in.Title
			for _, tg := range in.Tags {
				l += " #" + tg
			}
			if in.Due != "" {
				l += " [due: " + in.Due + "]"
			}
			for _, k := range sortedKeys(in.Attrs) {
				l += " [" + k + ": " + in.Attrs[k] + "]"
			}
			text := strings.TrimRight(pg.Text, "\n")
			if text != "" {
				text += "\n"
			}
			d.write(pg, text+l+"\n")
			t, _ := task(pg, len(pg.lines())-1, l)
			return map[string]any{"task": t}, nil
		},
		"task.update": func(p json.RawMessage) (any, error) {
			var in struct {
				ID    string
				Title *string
				Done  *bool
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			return d.changeTask(in.ID, in.Title, in.Done)
		},
		"task.complete": func(p json.RawMessage) (any, error) {
			var in struct{ ID string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			done := true
			return d.changeTask(in.ID, nil, &done)
		},
		"note.list": func(p json.RawMessage) (any, error) {
			var in struct {
				Prefix string
				Recent bool
				Tags   []string
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for _, name := range sortedKeys(d.pages) {
				pg := d.pages[name]
				if !strings.HasPrefix(name, in.Prefix) || (len(in.Tags) > 0 && !slices.ContainsFunc(in.Tags, func(t string) bool { return slices.Contains(pg.Tags, t) })) {
					continue
				}
				out = append(out, d.note(pg, false))
			}
			return map[string]any{"notes": out}, nil
		},
		"note.get": func(p json.RawMessage) (any, error) {
			var in struct{ ID string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, err := d.page(in.ID)
			if err != nil {
				return nil, err
			}
			return map[string]any{"note": d.note(pg, true)}, nil
		},
		"note.create": d.writeNote(true),
		"note.update": d.writeNote(false),
		"page.create": func(p json.RawMessage) (any, error) {
			var in struct{ Title, Folder string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			if in.Folder == "" {
				in.Folder = "Lists"
			}
			name := in.Folder + "/" + in.Title
			if _, ok := d.pages[name]; ok {
				return nil, fmt.Errorf("%s already exists", name)
			}
			pg := &Page{Name: name, Text: "# " + in.Title + "\n\n", Modified: d.now()}
			d.pages[name] = pg
			return map[string]any{"note": d.note(pg, true)}, nil
		},
		"item.list": func(p json.RawMessage) (any, error) {
			var in struct{ Page string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, err := d.page(in.Page)
			if err != nil {
				return nil, err
			}
			out := []map[string]any{}
			for i, l := range pg.lines() {
				m := listLine.FindStringSubmatch(l)
				if m == nil {
					continue
				}
				out = append(out, map[string]any{"id": pg.Name + ":" + itoa(i+1), "page": pg.Name, "text": m[4], "task": m[2] != "", "done": m[3] == "x" || m[3] == "X", "was": l})
			}
			if len(out) > 0 {
				out[0]["first"], out[len(out)-1]["last"] = true, true
			}
			return map[string]any{"items": out}, nil
		},
		"item.add": func(p json.RawMessage) (any, error) {
			var in struct {
				Page, Text string
				Bullet     bool
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, err := d.page(in.Page)
			if err != nil {
				return nil, err
			}
			// A task, unless asked for a bullet or the page is a list of bullets already.
			l := "- [ ] " + in.Text
			if in.Bullet || pg.hint() == "list" && slices.ContainsFunc(pg.lines(), listLine.MatchString) {
				l = "- " + in.Text
			}
			text := pg.Text
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			return d.write(pg, text+l+"\n"), nil
		},
		"item.update": func(p json.RawMessage) (any, error) {
			var in struct {
				ID, Was string
				Text    *string
				Done    *bool
			}
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, lines, i, err := d.line(in.ID, in.Was)
			if err != nil {
				return nil, err
			}
			m := listLine.FindStringSubmatch(lines[i])
			if m == nil {
				return nil, hplugin.ErrChanged
			}
			text, box := m[4], m[2]
			if in.Text != nil {
				text = *in.Text
			}
			if in.Done != nil && box != "" {
				box = map[bool]string{true: "[x] ", false: "[ ] "}[*in.Done]
			}
			lines[i] = m[1] + "- " + box + text
			return d.write(pg, strings.Join(lines, "\n")+"\n"), nil
		},
		"item.delete": func(p json.RawMessage) (any, error) {
			var in struct{ ID, Was string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, lines, i, err := d.line(in.ID, in.Was)
			if err != nil {
				return nil, err
			}
			return d.write(pg, strings.Join(slices.Delete(lines, i, i+1), "\n")+"\n"), nil
		},
		"item.move": func(p json.RawMessage) (any, error) {
			var in struct{ ID, Was, Dir string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, lines, i, err := d.line(in.ID, in.Was)
			if err != nil {
				return nil, err
			}
			j := i - 1
			if in.Dir == "down" {
				j = i + 1
			}
			if j < 0 || j >= len(lines) || listLine.FindString(lines[j]) == "" {
				return nil, fmt.Errorf("it can't go further %s", in.Dir)
			}
			lines[i], lines[j] = lines[j], lines[i]
			return d.write(pg, strings.Join(lines, "\n")+"\n"), nil
		},
		"page.versions": func(p json.RawMessage) (any, error) {
			var in struct{ Page string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			vs := slices.Clone(d.versions[in.Page])
			slices.Reverse(vs)
			return map[string]any{"versions": vs}, nil
		},
		"page.restore": func(p json.RawMessage) (any, error) {
			var in struct{ Page, Version, Expect string }
			if err := decode(p, &in); err != nil {
				return nil, err
			}
			pg, err := d.page(in.Page)
			if err != nil {
				return nil, err
			}
			if in.Expect != "" && in.Expect != pg.Text {
				return nil, hplugin.ErrChanged
			}
			for _, v := range d.versions[in.Page] {
				if v.ID == in.Version {
					return d.write(pg, v.text), nil
				}
			}
			return nil, fmt.Errorf("version %s: %w", in.Version, errNotFound)
		},
	}))
}

func (d *Demo) changeTask(id string, title *string, done *bool) (any, error) {
	pg, lines, i, err := d.line(id, "")
	if err != nil {
		return nil, err
	}
	m := listLine.FindStringSubmatch(lines[i])
	if m == nil || m[2] == "" {
		return nil, fmt.Errorf("task %s: %w", id, errNotFound)
	}
	text, box := m[4], m[2]
	if title != nil {
		// a new title keeps the task's attributes and due date
		text = *title + strings.Join(attrRe.FindAllString(m[4], -1), "")
	}
	if done != nil {
		box = map[bool]string{true: "[x] ", false: "[ ] "}[*done]
	}
	lines[i] = m[1] + "- " + box + text
	d.write(pg, strings.Join(lines, "\n")+"\n")
	t, _ := task(pg, i, lines[i])
	return map[string]any{"task": t}, nil
}

func (d *Demo) writeNote(create bool) func(json.RawMessage) (any, error) {
	return func(p json.RawMessage) (any, error) {
		var in struct{ ID, Append, Body string }
		if err := decode(p, &in); err != nil {
			return nil, err
		}
		pg, ok := d.pages[in.ID]
		if !ok {
			if !create {
				return nil, fmt.Errorf("page %s: %w", in.ID, errNotFound)
			}
			pg = &Page{Name: in.ID}
			d.pages[in.ID] = pg
		}
		text := in.Body
		if in.Append != "" {
			text = strings.TrimRight(pg.Text, "\n") + "\n" + in.Append + "\n"
		}
		d.write(pg, text)
		return map[string]any{"note": d.note(pg, true)}, nil
	}
}
