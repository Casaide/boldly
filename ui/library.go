package ui

import (
	"slices"
	"strings"
)

// bucket is a letter range of a browsable list, by sort name.
type bucket struct {
	ID, Label, From, Before string
}

// buckets cover a whole list: names before "a" (digits, symbols), then letter ranges.
var buckets = []bucket{
	{"#", "#", "", "a"}, {"a-c", "A–C", "a", "d"}, {"d-f", "D–F", "d", "g"}, {"g-i", "G–I", "g", "j"},
	{"j-l", "J–L", "j", "m"}, {"m-o", "M–O", "m", "p"}, {"p-r", "P–R", "p", "s"}, {"s-t", "S–T", "s", "u"},
	{"u-z", "U–Z", "u", ""},
}

// Library is the filter over a browsable list: any verb that takes search (and from and
// before, which an old ?bucket= address still narrows by).
type Library struct {
	Q      string
	URL    string // the button, which the filter asks
	Narrow string // what the names are narrowed to: "“ali”", or "A–C" from an old address

	NoSearch bool   // the list can't be searched by name, only narrowed by a filter routine
	Filters  []Chip // the person's filter routines for what the list holds
	In       string // the filter routine it is narrowed by, by title
}

// Chip is a filter routine at the foot of a list: on narrows the list to what it keeps.
type Chip struct {
	Label, URL string
	On         bool
}

// browse narrows params to the location's filter, or an old address's letter range.
func browse(params map[string]any, loc Location) *Library {
	lib := &Library{Q: loc.Q, URL: Location{Routine: loc.Routine, Button: loc.Button}.URL()}
	switch {
	case loc.Q != "":
		params["search"] = loc.Q
		lib.Narrow = "“" + loc.Q + "”"
	case loc.Bucket != "":
		b := buckets[slices.IndexFunc(buckets, func(b bucket) bool { return b.ID == loc.Bucket })]
		lib.Narrow = b.Label
		if b.From != "" {
			params["from"] = b.From
		}
		if b.Before != "" {
			params["before"] = b.Before
		}
	}
	return lib
}

func validBucket(id string) bool {
	return slices.ContainsFunc(buckets, func(b bucket) bool { return b.ID == id })
}

func cleanQuery(q string) string {
	q = strings.TrimSpace(q)
	if len(q) > 60 {
		q = q[:60]
	}
	return q
}
