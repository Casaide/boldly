package ui

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/casaide/boldly/adapter"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly/shelf"
	"github.com/casaide/boldly/view"
)

// ItemBay is one item opened in the bay: its card, what can be done to it, where it can go,
// and playing it here when it streams.
type ItemBay struct {
	Card     *view.Card
	PlayHere string // URL that plays it on this screen; "" when it doesn't stream
	Playing  bool
	// Where the person left off ("12:00"), and how long it is: then the main press continues
	// from there and Restart (here, or RestartMain where Main plays) starts it over.
	Left, Length string
	Restart      string
	RestartMain  *view.Button
	Video        *view.Video
	// Audio and Subs are the track choices for playing here, as links.
	Audio, Subs []TrackLink
	// Targets are where it can be sent, one chip each: a picked param of an item verb
	// (a device to play on). Offline ones are shown dimmed and can't be pressed.
	Targets    []view.Button
	TargetVerb string
	AllOffline bool
	// Where it plays, said once: one press (Main, or PlayHere when Main is nil) goes where this
	// screen last sent it, this screen until then; a chip naming Where opens the others, the
	// Online ones and the Offline folded to a count.
	Main        *view.Button
	Where       string
	TargetShort string // the main press's word: the verb's first, "Play"
	Online      []view.Button
	Offline     []view.Button
	Actions     []view.Button
	Children    *view.View
	ChildrenFor string        // the children's heading
	FullText    string        // the card's text, folded away under the children it would repeat
	Picture     string        // the item itself as a picture, large
	More        []Section     // further lists about it, folded away
	Editing     bool          // it is a list changed in place: the list is the page
	Prev, Next  string        // the item before and after it where it sits, as URLs
	Out         string        // where it sits: the album or folder, as a URL
	Up          string        // back to the list
	Kept        string        // how far its copy on this device has got: "Downloaded", "Downloading 40%"
	Page        template.HTML // the card's text as a formatted page, when it is Markdown
}

// Section is a titled list folded away under an item.
type Section struct {
	Title string
	View  *view.View
}

// TrackLink picks an audio or subtitle track for playing here.
type TrackLink struct {
	Label string
	URL   string
	On    bool
}

// item opens loc.Item of what button b shows: by the entity's own get verb when it has one,
// else from the list itself.
func (u *UI) item(ctx context.Context, b routine.Button, loc, here Location) (*ItemBay, string, error) {
	cat := u.host.Catalog()
	vb, _ := cat.Verb(b.Call)
	ent, _ := cat.Entity(vb.Result)
	now := u.opts.Now()
	obj, err := u.itemObject(ctx, b, loc)
	if err != nil {
		return nil, "", err
	}
	ib := &ItemBay{Card: view.CardOf(obj, ent, now), Up: here.URL()}
	title := ib.Card.Title
	id := view.Field(ent.ID, obj, now)
	resume := 0
	var download *view.Button
	if ent.Play != nil {
		if src := view.Field(ent.Play.Src, obj, now); src != "" {
			resume, _ = strconv.Atoi(view.Field(ent.Play.Resume, obj, now))
			if u.opts.Shelf != nil {
				if at, ok := u.opts.Shelf.Place(ctx, id); ok {
					resume = at // where they got to while its source couldn't hear
				}
				download, ib.Kept = u.download(ctx, id, src, title, ib.Card.Image, obj)
			}
			if ent.Play.Length != "" {
				ib.Length = view.Field("${"+ent.Play.Length+"|min}", obj, now)
			}
			p := loc
			p.Play, p.At = true, -1
			ib.PlayHere, ib.Playing = p.URL(), loc.Play
			if resume > 0 {
				ib.Left = clock(resume)
				p.At = 0
				ib.Restart = p.URL()
			}
			if loc.Play {
				start := resume
				if loc.At >= 0 {
					start = loc.At
				}
				ps := playSession()
				ib.Video = &view.Video{Title: title, Src: streamURL(src, loc, ps), Poster: ib.Card.Image,
					Item: id, Start: start, Session: ps, Report: "/" + playedPath}
				ib.Audio = trackLinks(obj, ent.Play.Audio, loc, false)
				ib.Subs = trackLinks(obj, ent.Play.Subs, loc, true)
			}
		}
	}
	for _, iv := range cat.ItemVerbs(vb.Result) {
		v, _ := cat.Verb(iv.ID)
		if v.Tier != "act" || !offered(v, obj, now) || !u.host.Allowed(ctx, iv.ID) {
			continue
		}
		btns, targets, picked := u.itemButtons(cat, v, iv.Param, id, obj)
		ib.Actions = append(ib.Actions, btns...)
		if picked && ib.TargetVerb == "" {
			ib.TargetVerb = v.Title
			ib.TargetShort, _, _ = strings.Cut(v.Title, " ")
		}
		if len(targets) > 0 {
			ib.Targets, ib.TargetVerb = targets, v.Title
			ib.TargetShort, _, _ = strings.Cut(v.Title, " ")
			ib.AllOffline = true
			for _, t := range targets {
				ib.AllOffline = ib.AllOffline && t.Disabled
				if t.Disabled {
					ib.Offline = append(ib.Offline, t)
					continue
				}
				ib.Online = append(ib.Online, t)
				if t.Label == loc.Picks[t.Verb] {
					m := t
					ib.Main, ib.Where = &m, t.Label
				}
			}
			if ib.Main == nil && ib.PlayHere == "" && len(ib.Online) > 0 {
				ib.Main, ib.Where = &ib.Online[0], ib.Online[0].Label
			}
		}
	}
	ib.Actions = append(ib.Actions, u.itemRoutines(ctx, vb.Result, title, loc.Item)...)
	if download != nil {
		ib.Actions = append(ib.Actions, *download)
	}
	u.holdAway(ib.Actions)
	u.holdAway(ib.Targets)
	u.holdAway(ib.Online)
	if ib.Main != nil {
		u.holdAway([]view.Button{*ib.Main})
		if a := u.host.Availability(u.host.Source(ib.Main.Verb)); !a.Up {
			ib.Main.Disabled, ib.Main.Why = true, a.Source+" unavailable"
		}
		if resume > 0 {
			ib.RestartMain = fromStart(*ib.Main)
		}
	}
	ib.Picture = view.Field(ent.Picture, obj, now)
	if pa := ent.Parent; pa != nil && ent.Children != nil && shown(pa.When, obj) {
		if parent := view.Field(pa.Field, obj, now); parent != "" {
			ib.Prev, ib.Next = u.siblings(ctx, cat, ent, parent, id, loc)
			out := loc
			out.Item, out.Play, out.Audio, out.Sub = parent, false, -1, -1
			ib.Out = out.URL()
		}
	}
	childFixed := false // its children are lines with nothing more to them: a list's items
	if ch := ent.Children; ch != nil && (ch.When == "" || view.Field(ch.When, obj, now) != "") {
		cv, _ := cat.Verb(ch.Verb)
		if res, err := u.host.Call(ctx, ch.Verb, map[string]any{ch.Param: id}); err == nil {
			cent, _ := cat.Entity(cv.Result)
			childFixed = cent.Fixed
			v, objs := view.Result(res, cv, cent, now)
			u.inline(ctx, &v, objs, cat, cv.Result)
			if !v.Empty() || cv.Shape == "list" {
				ib.Children, ib.ChildrenFor = &v, cmp.Or(view.Field(ch.Title, obj, now), cv.Title)
				if ib.Card != nil && !v.Empty() {
					ib.FullText, ib.Card.Text = ib.Card.Text, ""
				}
			}
		}
	}
	if ent.Markdown && ib.Children == nil && ib.Card != nil && ib.Card.Text != "" {
		ib.Page = pageHTML(ib.Card.Text, ib.Card.Title, func(page string) string {
			l := loc
			l.Item, l.Play, l.Audio, l.Sub = page, false, -1, -1
			return l.URL()
		})
		ib.Card.Text = ""
	}
	ib.Editing = ib.Children != nil && ib.Children.Kind == view.KindList && (ib.Children.List.Editable() || len(ib.Children.List.Items) == 0 && len(ib.Actions) > 0 && childFixed)
	for _, m := range ent.More {
		if m.When != "" && view.Field(m.When, obj, now) == "" || !u.host.Allowed(ctx, m.Verb) {
			continue
		}
		mv, _ := cat.Verb(m.Verb)
		if res, err := u.host.Call(ctx, m.Verb, map[string]any{m.Param: id}); err == nil {
			ment, _ := cat.Entity(mv.Result)
			v, objs := view.Result(res, mv, ment, now)
			u.inline(ctx, &v, objs, cat, mv.Result)
			if !v.Empty() {
				ib.More = append(ib.More, Section{Title: cmp.Or(view.Field(m.Title, obj, now), mv.Title), View: &v})
			}
		}
	}
	return ib, title, nil
}

// itemObject is loc.Item of what button b shows, as its source gave it: by the entity's own
// get verb when it has one, else from the list itself.
func (u *UI) itemObject(ctx context.Context, b routine.Button, loc Location) (map[string]any, error) {
	cat := u.host.Catalog()
	vb, _ := cat.Verb(b.Call)
	ent, _ := cat.Entity(vb.Result)
	now := u.opts.Now()
	var obj map[string]any
	for _, iv := range cat.ItemVerbs(vb.Result) {
		gv, _ := cat.Verb(iv.ID)
		if gv.Tier != "read" || (gv.Shape != "card" && gv.Shape != "document") || !u.host.Allowed(ctx, iv.ID) {
			continue
		}
		res, err := u.lastOr(u.host.Call(ctx, iv.ID, map[string]any{iv.Param: loc.Item}))
		if err != nil {
			return nil, err
		}
		at := res
		if gv.Items != "" {
			at, _ = view.Lookup(res, gv.Items)
		}
		obj, _ = at.(map[string]any)
		break
	}
	if obj == nil {
		params := map[string]any{}
		for k, v := range b.With {
			params[k] = v
		}
		if vb.Browse {
			browse(params, loc)
		}
		res, err := u.lastOr(u.host.Call(ctx, b.Call, params))
		if err != nil {
			return nil, err
		}
		_, objs := view.Result(res, vb, ent, now)
		for _, o := range objs {
			if view.Field(ent.ID, o, now) == loc.Item {
				obj = o
				break
			}
		}
	}
	if obj == nil {
		return nil, fmt.Errorf("no item %q", loc.Item)
	}
	return obj, nil
}

// siblings are the items before and after id in its parent, as URLs; "" at either end.
func (u *UI) siblings(ctx context.Context, cat *routine.Catalog, ent routine.Entity, parent, id string, loc Location) (prev, next string) {
	cv, _ := cat.Verb(ent.Children.Verb)
	res, err := u.host.Call(ctx, ent.Children.Verb, map[string]any{ent.Children.Param: parent})
	if err != nil {
		return "", ""
	}
	cent, _ := cat.Entity(cv.Result)
	_, objs := view.Result(res, cv, cent, u.opts.Now())
	at := func(i int) string {
		if i < 0 || i >= len(objs) {
			return ""
		}
		l := loc
		l.Item, l.Play, l.Audio, l.Sub = view.Field(cent.ID, objs[i], u.opts.Now()), false, -1, -1
		return l.URL()
	}
	for i, o := range objs {
		if view.Field(cent.ID, o, u.opts.Now()) == id {
			return at(i - 1), at(i + 1)
		}
	}
	return "", ""
}

// itemButtons are an act verb's buttons on one item: its toggles, one per choice, one per
// target of a picked param, or one plain button asking for whatever else it needs.
func (u *UI) itemButtons(cat *routine.Catalog, v routine.Verb, param, id string, obj map[string]any) (btns, targets []view.Button, picked bool) {
	base := base(v, param, id, obj)
	for _, t := range v.Toggles {
		if shown(t.When, obj) {
			btns = append(btns, toggle(v, param, id, t, obj))
		}
	}
	for cp, tpl := range v.Choices {
		s, err := cat.Slot(v.ID, cp)
		if err != nil {
			continue
		}
		for _, c := range s.Choices {
			p := clone(base)
			p[cp] = c
			btns = append(btns, view.Button{Label: strings.ReplaceAll(tpl, "{}", fmt.Sprint(c)), Verb: v.ID, Params: encode(p), Confirm: v.Confirm})
		}
	}
	if len(v.Toggles) > 0 || len(v.Choices) > 0 {
		return btns, nil, false
	}
	var asks []string
	for _, pm := range cat.Params(v.ID) {
		if _, filled := base[pm.Name]; filled || pm.Optional {
			continue
		}
		if s, err := cat.Slot(v.ID, pm.Name); err == nil && s.From != "" {
			for _, o := range s.Options {
				p := clone(base)
				p[pm.Name] = o.Value
				label := o.Label
				if label == "" {
					label = fmt.Sprint(o.Value)
				}
				targets = append(targets, view.Button{Label: label, Verb: v.ID, Params: encode(p), Disabled: !o.Live, Why: o.Why, Confirm: v.Confirm})
			}
			// A param picked from a list is chosen, never typed: before the list is read
			// there is nothing to choose yet, and no box to type into either.
			return nil, targets, true
		}
		asks = append(asks, pm.Name)
	}
	btn := u.actButton(cat, v, v.Title, base, asks)
	return []view.Button{btn}, nil, false
}

// actButton is a button for an act verb with fixed params, asking a person for the rest.
func (u *UI) actButton(cat *routine.Catalog, v routine.Verb, label string, with map[string]any, ask []string) view.Button {
	b := view.Button{Label: label, Verb: v.ID, Params: encode(with), Confirm: v.Confirm}
	for _, name := range ask {
		a := view.Ask{Param: name, Label: humanize(name)}
		if s, err := cat.Slot(v.ID, name); err == nil {
			if len(s.Options) > 0 {
				for _, o := range s.Options {
					a.Choices = append(a.Choices, view.Choice{Value: fmt.Sprint(o.Value), Label: o.Label, Live: o.Live})
				}
			} else {
				for _, c := range s.Choices {
					a.Choices = append(a.Choices, view.Choice{Value: fmt.Sprint(c), Label: fmt.Sprint(c), Live: true})
				}
			}
			if s.Default != nil {
				a.Default = fmt.Sprint(s.Default)
			}
		}
		b.Ask = append(b.Ask, a)
	}
	return b
}

// inline puts what is done in a row onto each row: the tick on a checklist's tasks, and the
// buttons of verbs the manifest marks row on a list's rows. A list is otherwise for picking.
func (u *UI) inline(ctx context.Context, v *view.View, objs []map[string]any, cat *routine.Catalog, entity string) {
	ent, _ := cat.Entity(entity)
	now := u.opts.Now()
	for _, iv := range cat.ItemVerbs(entity) {
		vb, _ := cat.Verb(iv.ID)
		if vb.Tier != "act" || !u.host.Allowed(ctx, iv.ID) {
			continue
		}
		for i, o := range objs {
			id := view.Field(ent.ID, o, now)
			switch {
			case v.Kind == view.KindTasks && i < len(v.Tasks.Items):
				for _, t := range vb.Toggles {
					if t.Field == ent.Done {
						b := toggle(vb, iv.Param, id, t, o)
						v.Tasks.Items[i].Toggle = &b
					}
				}
			case v.Kind == view.KindList && vb.Row && i < len(v.List.Items) && offered(vb, o, now):
				it := &v.List.Items[i]
				for _, b := range u.rowButtons(cat, vb, iv.Param, id, o) {
					b.Done = b.Label + " · " + it.Label
					switch {
					case b.Toggle != "" && b.Toggle == ent.Done && it.Check == nil:
						b := b
						it.Check = &b
					case b.Fold && len(b.Ask) == 1 && b.Ask[0].Param == ent.Label && it.Edit == nil:
						b := b
						b.Fold = false
						it.Edit = &b
					default:
						it.Actions = append(it.Actions, b)
					}
				}
			}
		}
	}
	if v.Kind == view.KindList { // two-press buttons go last, away from the thumb
		for i := range v.List.Items {
			slices.SortStableFunc(v.List.Items[i].Actions, func(a, b view.Button) int {
				return boolCmp(a.Confirm || a.Danger, b.Confirm || b.Danger)
			})
		}
	}
}

func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// offered reports whether an item verb applies to this item, by its when template.
func offered(vb routine.Verb, o map[string]any, now time.Time) bool {
	return vb.When == "" || view.Field(vb.When, o, now) != ""
}

// toggle is the button that flips t on one item.
func toggle(vb routine.Verb, param, id string, t routine.Toggle, o map[string]any) view.Button {
	on, _ := view.Lookup(o, t.Field)
	label := t.Off
	if on == true {
		label = t.On
	}
	p := base(vb, param, id, o)
	p[t.Param] = on != true
	return view.Button{Label: label, Verb: vb.ID, Params: encode(p), Confirm: vb.Confirm, Toggle: t.Field, On: on == true}
}

// base is the params every button of an item verb sends: the item's id, and the params
// the manifest fills from the item's fields (the line as read, say).
func base(vb routine.Verb, param, id string, o map[string]any) map[string]any {
	p := map[string]any{param: id}
	for name, tpl := range vb.Fill {
		p[name] = view.Field(tpl, o, time.Now())
	}
	return p
}

// shown reports whether a when template holds for an item; an empty one always does.
func shown(when string, o map[string]any) bool {
	return when == "" || view.Field(when, o, time.Now()) != ""
}

// rowButtons are a row verb's buttons on a row: its toggles and presets, an edit that asks
// for what is there now, one button with a select for each of its choices ("Silence" with
// 1h, 8h, 24h), or the verb itself.
func (u *UI) rowButtons(cat *routine.Catalog, vb routine.Verb, param, id string, o map[string]any) []view.Button {
	var out []view.Button
	for _, t := range vb.Toggles {
		if shown(t.When, o) {
			out = append(out, toggle(vb, param, id, t, o))
		}
	}
	for _, pr := range vb.Presets {
		if shown(pr.When, o) {
			p := base(vb, param, id, o)
			p[pr.Param] = pr.Value
			out = append(out, view.Button{Label: pr.Label, Verb: vb.ID, Params: encode(p), Confirm: vb.Confirm})
		}
	}
	if len(vb.Edit) > 0 {
		b := view.Button{Label: "Edit", Verb: vb.ID, Params: encode(base(vb, param, id, o)), Fold: true}
		for _, name := range vb.Edit {
			cur, _ := view.Lookup(o, name)
			b.Ask = append(b.Ask, view.Ask{Param: name, Label: humanize(name), Default: fmt.Sprint(cur)})
		}
		out = append(out, b)
	}
	for cp, tpl := range vb.Choices {
		s, err := cat.Slot(vb.ID, cp)
		if err != nil || len(s.Choices) == 0 {
			continue
		}
		a := view.Ask{Param: cp, Label: strings.TrimSpace(strings.Split(tpl, "{}")[0])}
		for _, c := range s.Choices {
			a.Choices = append(a.Choices, view.Choice{Value: fmt.Sprint(c), Label: strings.ReplaceAll(tpl, "{}", fmt.Sprint(c)), Live: true})
		}
		out = append(out, view.Button{Label: a.Label, Verb: vb.ID, Params: encode(base(vb, param, id, o)), Ask: []view.Ask{a}, Confirm: vb.Confirm})
	}
	if len(vb.Toggles)+len(vb.Presets)+len(vb.Edit)+len(vb.Choices) == 0 {
		out = append(out, view.Button{Label: vb.Title, Verb: vb.ID, Params: encode(base(vb, param, id, o)), Confirm: vb.Confirm, Danger: vb.Danger})
	}
	return out
}

func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func encode(m map[string]any) string {
	if m == nil {
		m = map[string]any{}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// humanize turns a param name like "silenceHours" into "Silence hours".
func humanize(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
			r += 'a' - 'A'
		}
		if i == 0 && r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// streamURL is the stream with the chosen tracks.
func streamURL(stream string, loc Location, ps string) string {
	q := url.Values{}
	if ps != "" {
		q.Set("ps", ps)
	}
	if loc.Audio >= 0 {
		q.Set("audio", strconv.Itoa(loc.Audio))
	}
	if loc.Sub >= 0 {
		q.Set("sub", strconv.Itoa(loc.Sub))
	}
	if len(q) == 0 {
		return stream
	}
	return stream + "?" + q.Encode()
}

// trackLinks are links for a list of {index, title, default} tracks of the item.
func trackLinks(obj map[string]any, field string, loc Location, subs bool) []TrackLink {
	raw, _ := view.Lookup(obj, field)
	tracks, _ := raw.([]any)
	if field == "" || len(tracks) == 0 {
		return nil
	}
	var out []TrackLink
	loc.At = -1 // a track is changed mid-film: it carries on from where the player last said
	if subs {
		off := loc
		off.Sub = -1
		out = append(out, TrackLink{"Off", off.URL(), loc.Sub < 0})
	}
	for _, x := range tracks {
		t, _ := x.(map[string]any)
		n, _ := t["index"].(float64)
		title, _ := t["title"].(string)
		def, _ := t["default"].(bool)
		l, on := loc, false
		if subs {
			l.Sub, on = int(n), loc.Sub == int(n)
		} else {
			l.Audio = int(n)
			on = loc.Audio == int(n) || loc.Audio < 0 && def
		}
		out = append(out, TrackLink{title, l.URL(), on})
	}
	return out
}

// lastOr is a call's answer, or, while its source is away, what it last answered.
func (u *UI) lastOr(res any, err error) (any, error) {
	var un *adapter.Unavailable
	if errors.As(err, &un) && un.Last != nil {
		return un.Last, nil
	}
	return res, err
}

// holdAway marks the presses whose source is unavailable: shown, saying why, not pressable.
func (u *UI) holdAway(bs []view.Button) {
	for i, b := range bs {
		if b.Verb == "" {
			continue
		}
		if a := u.host.Availability(u.host.Source(b.Verb)); !a.Up {
			bs[i].Disabled, bs[i].Why = true, a.Source+" unavailable"
		}
	}
}

// clock says a time into something as a clock would: "12:00", "1:02:13".
func clock(secs int) string {
	h, m, s := secs/3600, secs/60%60, secs%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// playSession names one playing on this screen, from start to stop: the stream is asked
// with it and the player reports with it.
func playSession() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// fromStart is a press that plays somewhere, made to play from the beginning.
func fromStart(b view.Button) *view.Button {
	params := map[string]any{}
	json.Unmarshal([]byte(b.Params), &params)
	params["start"] = 0
	b.Params = encode(params)
	return &b
}

// download is the press that keeps a copy of what plays here on this device, or removes
// the copy, and how far the copy has got; nil where this person can't keep copies.
func (u *UI) download(ctx context.Context, id, src, title, image string, obj map[string]any) (*view.Button, string) {
	if !u.host.Allowed(ctx, "downloads.add") {
		return nil, ""
	}
	c := u.opts.Shelf.Copy(id)
	switch c.State {
	case shelf.Kept:
		return &view.Button{Label: "Remove download", Verb: "downloads.remove", Params: encode(map[string]any{"id": id}), Danger: true, Confirm: true}, c.Label()
	case shelf.Fetching:
		return &view.Button{Label: "Stop download", Verb: "downloads.remove", Params: encode(map[string]any{"id": id}), Danger: true}, c.Label()
	}
	p := map[string]any{"id": id, "src": src}
	if title != "" {
		p["title"] = title
	}
	if strings.HasPrefix(image, "/") {
		p["image"] = image
	}
	if t, _ := obj["type"].(string); t == "movie" || t == "episode" || t == "video" || t == "music" {
		p["type"] = t
	}
	return &view.Button{Label: "Download", Verb: "downloads.add", Params: encode(p)}, c.Label()
}
