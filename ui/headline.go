package ui

import (
	"strconv"

	"github.com/casaide/boldly/view"
)

// Headline leads a list: how many there are, and, when its items have states, the worst
// of them and how many need a look.
type Headline struct {
	Count int
	Noun  string // what they are: the button's own name ("drives")
	State view.State
	Word  string // "Critical", "Warning", "OK", "to do" for a checklist; "" when the items have no states
	Need  int    // items warning or critical
	// Doing: items that are doing something (playing, paused) rather than standing well or
	// badly, by what they are doing.
	Doing map[view.State]int
}

// Big is the one word read first: the state when the items have one, else the count.
func (h Headline) Big() string {
	if h.Doing != nil {
		if n, ok := h.Doing[view.State(h.Noun)]; ok {
			return strconv.Itoa(n) // "1" playing, as the button and the station say
		}
		return strconv.Itoa(h.Count)
	}
	switch h.State {
	case view.StateCrit:
		return "Crit"
	case view.StateWarn:
		return "Warn"
	case view.StateOK:
		return "OK"
	}
	return strconv.Itoa(h.Count)
}

// Line follows it: "9 drives", or after a count "house jobs to do".
func (h Headline) Line() string {
	if h.Doing != nil {
		line := h.Noun
		for _, st := range []view.State{view.StatePlaying, view.StatePaused} {
			if n := h.Doing[st]; n > 0 && string(st) != h.Noun {
				line += " · " + strconv.Itoa(n) + " " + string(st)
			}
		}
		return line
	}
	if h.State != "" {
		return strconv.Itoa(h.Count) + " " + h.Noun
	}
	if h.Word != "" {
		return h.Noun + " " + h.Word
	}
	return h.Noun
}

// NeedText is "2 need a look", or "" when none do.
func (h Headline) NeedText() string {
	switch h.Need {
	case 0:
		return ""
	case 1:
		return "1 needs a look"
	}
	return strconv.Itoa(h.Need) + " need a look"
}

func headline(v view.View) *Headline {
	if v.Kind == view.KindTasks && v.Tasks != nil {
		// A checklist: how many are still to do.
		h := &Headline{}
		for _, t := range v.Tasks.Items {
			if !t.Done {
				h.Count++
			}
		}
		if h.Count == 0 {
			return nil
		}
		h.Word = "to do"
		return h
	}
	if v.Kind != view.KindList || v.List == nil || len(v.List.Items) == 0 {
		return nil
	}
	h := &Headline{Count: max(len(v.List.Items), v.List.Total)} // all there are, not one page
	stated := false
	for _, it := range v.List.Items {
		switch it.State {
		case view.StateCrit:
			h.Need++
			h.State = view.StateCrit
		case view.StateWarn:
			h.Need++
			if h.State != view.StateCrit {
				h.State = view.StateWarn
			}
		case view.StatePlaying, view.StatePaused:
			if h.Doing == nil {
				h.Doing = map[view.State]int{}
			}
			h.Doing[it.State]++
			continue
		case "":
			continue
		}
		stated = true
	}
	if h.Doing != nil && !stated {
		h.State = view.StatePlaying // coloured as playing
		return h
	}
	h.Doing = nil
	switch {
	case h.State == view.StateCrit:
		h.Word = "Critical"
	case h.State == view.StateWarn:
		h.Word = "Warning"
	case stated:
		h.Word, h.State = "OK", view.StateOK
	}
	return h
}
