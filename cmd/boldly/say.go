package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/casaide/boldly/act"
	"github.com/casaide/boldly/view"
)

// only is the routines, and the verbs of source.
func only(all []act.Action, source string) []act.Action {
	return slices.DeleteFunc(all, func(a act.Action) bool { return a.Kind == "verb" && a.Source != source })
}

// say writes an answer in words, for a person at a terminal.
func say(w io.Writer, e *act.Engine, v any, colour bool) error {
	st := func(code, s string) string {
		if !colour {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	bold := func(s string) string { return st("1", s) }
	dim := func(s string) string { return st("2", s) }
	tier := func(t string) string {
		if t == "act" {
			return st("33", "acts ")
		}
		return st("36", "reads")
	}
	switch x := v.(type) {
	case []act.Action:
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, a := range x {
			from := a.Source
			if a.Kind == "routine" {
				from = "routine"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", bold(a.Name), tier(a.Tier), a.Title, dim(from))
		}
		return tw.Flush()
	case act.Opened:
		fmt.Fprintf(w, "%s  %s  %s\n", bold(x.Name), x.Title, tier(x.Tier))
		if x.Says != "" {
			fmt.Fprintf(w, "  %s\n", x.Says)
		}
		if len(x.Runs) > 0 {
			fmt.Fprintf(w, "  %s %s\n", dim("made of"), strings.Join(x.Runs, ", "))
		}
		if len(x.Params) > 0 {
			fmt.Fprintf(w, "  %s %s\n", dim("takes"), strings.Join(x.Params, ", "))
		}
	case act.Trial:
		cat := e.Host.Catalog()
		for _, s := range x.Steps {
			if s.Verb == "" {
				continue
			}
			if vb, _ := cat.Verb(s.Verb); vb.Tier == "act" {
				fmt.Fprintf(w, "%s  %s %s  %s\n", st("33", "would"), bold(s.Verb), with(s.With), dim("(held back)"))
				continue
			}
			fmt.Fprintf(w, "%s  %s %s  %s\n", st("36", "read "), bold(s.Verb), with(s.With), dim("→ "+brief(s.Value)))
		}
		if len(x.Steps) == 0 {
			for _, h := range x.Held {
				fmt.Fprintf(w, "%s  %s %s  %s\n", st("33", "would"), bold(h.Verb), with(h.Params), dim("(held back)"))
			}
		}
		switch {
		case x.Error != "":
			fmt.Fprintf(w, "%s %s\n", st("31", "failed:"), x.Error)
		case len(x.Held) == 0:
			fmt.Fprintln(w, dim("nothing to hold back: it only reads"))
		default:
			fmt.Fprintln(w, dim(fmt.Sprintf("%d held back; run it to do them", len(x.Held))))
		}
	case view.View:
		if x.List == nil {
			fmt.Fprintln(w, compact(x))
			return nil
		}
		mark := map[view.State]string{view.StateOK: st("32", "●"), view.StateWarn: st("33", "●"), view.StateCrit: st("31", "●")}
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, it := range x.List.Items {
			var acts []string
			for _, b := range it.Actions {
				acts = append(acts, b.Label)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", cmp.Or(mark[it.State], " "), bold(it.Label), dim(it.Sub), it.Value, dim(strings.Join(acts, " ")))
		}
		return tw.Flush()
	default:
		if b := brief(v); b != "" && b != "{}" {
			fmt.Fprintf(w, "%s %s\n", st("32", "done"), dim(b))
		} else {
			fmt.Fprintln(w, st("32", "done"))
		}
	}
	return nil
}

// with is a call's params as Subroutine writes them: id: basil.
func with(p map[string]any) string {
	var out []string
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range p {
			if !yield(k) {
				return
			}
		}
	}) {
		if k == "in" {
			continue // the list it reads, from the step before
		}
		out = append(out, k+": "+strings.Trim(compact(p[k]), `"`))
	}
	return strings.Join(out, " ")
}

// brief is a result in a few words: how many things a list holds, or short JSON.
func brief(v any) string {
	if m, ok := v.(map[string]any); ok {
		for k, x := range m {
			if l, ok := x.([]any); ok && len(m) <= 2 {
				return fmt.Sprintf("%d %s", len(l), k)
			}
		}
	}
	if v == nil {
		return ""
	}
	s := compact(v)
	if r := []rune(s); len(r) > 60 {
		return string(r[:57]) + "…"
	}
	return s
}

// compact is v as one line of JSON, with < and > left as they are.
func compact(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return strings.TrimSpace(b.String())
}

// terminal reports whether w is a terminal, so words can have colour.
func terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
