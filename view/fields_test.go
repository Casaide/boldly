package view

import (
	"testing"
	"time"
)

func TestField(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	obj := map[string]any{"title": "Dune", "year": 2024.0, "minutes": 166.0, "avail": 171854454784.0, "percent": 94.2,
		"online": false, "acked": true, "tags": []any{"a", "b"}, "at": "2026-12-11T08:00:00Z",
		"series": "", "who": map[string]any{"name": "Ann"}, "frac": 0.42, "slug": "disk_space_usage",
		"line": "Dune (2021) [media: 8f3a] [due: 2026-12-20]"}
	for _, tc := range []struct{ tpl, want string }{
		{"title", "Dune"},   // a bare field name
		{"who.name", "Ann"}, // a path
		{"${title} (${year})", "Dune (2024)"},
		{"${percent|pct} · ${avail|bytes} free", "94% · 172 GB free"},
		{"${minutes|min}", "2 h 46 min"},
		{"${percent|atleast:90:warn:ok}", "warn"},
		{"${online|if:online:offline}", "offline"},
		{"${tags|join}", "a, b"},
		{"${at|ago}", "1 h ago"},
		{"${series|or:title}", "Dune"}, // empty falls back to another field
		{"${missing}", ""},
		{"${title|is:Dune|if:ok:off}", "ok"},
		{"${percent|is:1|if:yes:}", ""},
		{"${frac|frac}", "42%"},
		{"${slug|words}", "Disk space usage"},
		{"${year|prefix:Y}", "Y2024"},
		{"${missing|prefix:S}${year|prefix: E} || ${title}", " E2024"},
		{"${missing|prefix:S} || ${title}", "Dune"}, // an empty alternative falls through
		{"${title|in:Alien,Dune|if:yes:no}", "yes"},
		{"plain text", "plain text"},                           // not a field name: kept as written
		{"${line|plain}", "Dune (2021)"},                       // a line without its [key: value] attributes
		{"${line|plain:due}", "Dune (2021) [due: 2026-12-20]"}, // but for those named
	} {
		if got := Field(tc.tpl, obj, now); got != tc.want {
			t.Errorf("%q = %q, want %q", tc.tpl, got, tc.want)
		}
	}
}

// A date says as much as it needs to: the time today, the day this week, no year this year.
func TestDateIsRelative(t *testing.T) {
	now := time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC) // a Friday
	for at, want := range map[string]string{
		"2026-12-11T09:05:00Z": "Today 09:05",
		"2026-12-10T22:00:00Z": "Yesterday",
		"2026-12-07T10:00:00Z": "Monday",
		"2026-11-03T10:00:00Z": "3 Nov",
		"2024-12-03T10:00:00Z": "3 Dec 2024",
	} {
		if got := Field("${at|date}", map[string]any{"at": at}, now); got != want {
			t.Errorf("%s = %q, want %q", at, got, want)
		}
	}
}
