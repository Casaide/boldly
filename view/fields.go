package view

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	ref      = regexp.MustCompile(`\$\{([^}]*)\}`)
	bareName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)*$`)
	attrRE   = regexp.MustCompile(`\[([a-zA-Z][a-zA-Z0-9_-]*):\s*[^\]]*\]`)
)

// Field makes display text from an entity's fields, as a manifest maps them: a bare field
// name ("title"), or text with "${field|format:args}" inside. Formats are generic:
//
//	bytes, pct, min (minutes as "2 h 46 min"), ago, date, join,
//	atleast:N:a:b (a when the number is at least N, else b), if:a:b (a when set, else b),
//	or:field (another field when this one is empty), plain:keep (text without its
//	[key: value] attributes, but for those named), is:x (whether it is x),
//	frac (0.42 as "42%"), words ("disk_space_usage" as "Disk space usage"),
//	prefix:p (p before the value when it is set), in:a,b (whether it is one of them).
//
// "A || B" is A, or B when A comes out empty.
func Field(tpl string, obj map[string]any, now time.Time) string {
	if alts := strings.Split(tpl, " || "); len(alts) > 1 {
		for _, a := range alts {
			if v := Field(a, obj, now); strings.TrimSpace(v) != "" {
				return v
			}
		}
		return ""
	}
	if tpl == "" {
		return ""
	}
	if bareName.MatchString(tpl) {
		v, _ := Lookup(obj, tpl)
		return format(v, nil, obj, now)
	}
	return ref.ReplaceAllStringFunc(tpl, func(m string) string {
		parts := strings.Split(m[2:len(m)-1], "|")
		v, _ := Lookup(obj, strings.TrimSpace(parts[0]))
		for _, f := range parts[1:] {
			v = apply(v, strings.Split(f, ":"), obj, now)
		}
		return format(v, nil, obj, now)
	})
}

// Lookup reads a dotted path from decoded JSON.
func Lookup(obj any, path string) (any, bool) {
	cur := obj
	for _, k := range strings.Split(path, ".") {
		switch c := cur.(type) {
		case map[string]any:
			v, ok := c[k]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(k)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			cur = c[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

func apply(v any, f []string, obj map[string]any, now time.Time) any {
	arg := func(i int) string {
		if i < len(f) {
			return f[i]
		}
		return ""
	}
	n, isNum := num(v)
	switch f[0] {
	case "bytes":
		if isNum {
			return Bytes(int64(n))
		}
	case "pct":
		if isNum {
			return fmt.Sprintf("%.0f%%", n)
		}
	case "min":
		if isNum && n > 0 {
			h, m := int(n)/60, int(n)%60
			if h == 0 {
				return fmt.Sprintf("%d min", m)
			}
			return fmt.Sprintf("%d h %d min", h, m)
		}
		return ""
	case "ago":
		if t, ok := when(v); ok {
			return Ago(now.Sub(t))
		}
	case "date":
		if t, ok := when(v); ok {
			return Date(t, now)
		}
	case "join":
		if l, ok := v.([]any); ok {
			s := make([]string, len(l))
			for i, x := range l {
				s[i] = format(x, nil, obj, now)
			}
			return strings.Join(s, ", ")
		}
	case "atleast":
		lim, _ := strconv.ParseFloat(arg(1), 64)
		if isNum && n >= lim {
			return arg(2)
		}
		return arg(3)
	case "if":
		if set(v) {
			return arg(1)
		}
		return arg(2)
	case "prefix":
		if set(v) {
			return arg(1) + format(v, nil, obj, now)
		}
		return ""
	case "in":
		w := format(v, nil, obj, now)
		for _, x := range strings.Split(arg(1), ",") {
			if w != "" && w == x {
				return true
			}
		}
		return false
	case "is":
		return format(v, nil, obj, now) == arg(1)
	case "words": // an identifier for people: "disk_space_usage" is "Disk space usage"
		if w, ok := v.(string); ok {
			w = strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(w))
			if w != "" {
				w = strings.ToUpper(w[:1]) + w[1:]
			}
			return w
		}
	case "plain": // a line without its [key: value] attributes, but for those named
		if w, ok := v.(string); ok {
			keep := f[1:]
			w = attrRE.ReplaceAllStringFunc(w, func(a string) string {
				if slices.Contains(keep, attrRE.FindStringSubmatch(a)[1]) {
					return a
				}
				return ""
			})
			return strings.Join(strings.Fields(w), " ")
		}
	case "frac":
		if isNum {
			return fmt.Sprintf("%.0f%%", n*100)
		}
		return ""
	case "or":
		if !set(v) {
			w, _ := Lookup(obj, arg(1))
			return w
		}
	}
	return v
}

func format(v any, _ []string, _ map[string]any, _ time.Time) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "yes"
		}
		return "no"
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', 1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return fmt.Sprint(v)
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func set(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	}
	return true
}

func when(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

// Ago is a short "how long ago": "just now", "5 min ago", "3 h ago", "2 d ago".
func Ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d d ago", int(d.Hours()/24))
}

func fmtF(f string, x float64) string { return fmt.Sprintf(f, x) }

// Date is t as much as it needs saying from now: the time today, the day this week, the day
// and month this year, and the year before that.
func Date(t, now time.Time) string {
	t = t.In(now.Location())
	day := func(x time.Time) time.Time { y, m, d := x.Date(); return time.Date(y, m, d, 0, 0, 0, 0, x.Location()) }
	days := int(day(now).Sub(day(t)).Hours() / 24)
	switch {
	case days == 0:
		return "Today " + t.Format("15:04")
	case days == 1:
		return "Yesterday"
	case days > 1 && days < 7:
		return t.Format("Monday")
	case t.Year() == now.Year():
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}
