package shelf

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/casaide/boldly/plugin"
)

//go:embed downloads.cue
var manifest []byte

// Name is the plugin's name.
const Name = "downloads"

// Plugin is the shelf as an in-process plugin, so a routine keeps, lists and removes copies
// the way it does anything else: downloads.add, downloads.list, downloads.remove.
func (s *Shelf) Plugin() plugin.Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifest, nil
		}
		var job struct {
			Verb   string `json:"verb"`
			Params Item   `json:"params"`
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		switch job.Verb {
		case "downloads.add":
			if err := s.Keep(ctx, job.Params); err != nil {
				return nil, err
			}
			return json.Marshal(s.Copy(job.Params.ID))
		case "downloads.list":
			return json.Marshal(map[string]any{"media": s.list()})
		case "downloads.remove":
			return []byte("{}"), s.Remove(job.Params.ID)
		}
		return nil, fmt.Errorf("downloads: no verb %s", job.Verb)
	}
}

// list is the copies as media items: what they are, and how far each has got.
func (s *Shelf) list() []map[string]any {
	out := []map[string]any{}
	for _, c := range s.Copies() {
		// Its sub-line says how far the copy has got.
		m := map[string]any{"id": c.ID, "provider": Name, "title": c.Title, "type": cmp.Or(c.Type, "video"), "collection": c.Label()}
		if c.Image != "" {
			m["image"] = c.Image
		}
		out = append(out, m)
	}
	return out
}

// Label says how far a copy has got, in a word or two.
func (c Copy) Label() string {
	switch c.State {
	case Kept:
		return "Downloaded"
	case Fetching:
		return fmt.Sprintf("Downloading %d%%", c.Percent())
	case Failed:
		return fmt.Sprintf("Stopped at %d%%", c.Percent())
	}
	return ""
}
