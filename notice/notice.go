// Package notice is Boldly's own board of notices: what routines tell a person. It is an
// in-process plugin, so a notice is told, listed and cleared through the same contract as
// any adapter, and a routine says "tell me" as one step.
package notice

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"
)

//go:embed notice.cue
var manifest []byte

// Name is the plugin's name.
const Name = "notice"

// max is how many notices a person's board keeps: the newest.
const max = 50

// Notice is one thing told.
type Notice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Open  string `json:"open,omitempty"`
	At    string `json:"at"`
}

// Board keeps each person's notices, in Dir (notices.json) when it is set, else in memory.
// Also, when set, is told too (the phone's own notification).
type Board struct {
	Dir  string
	Now  func() time.Time
	Also func(ctx context.Context, title, text string)

	mu     sync.Mutex
	loaded bool
	by     map[string][]Notice // person id -> newest first
}

// Plugin is the board as an in-process plugin, for app.Options.Plugins.
func (b *Board) Plugin() plugin.Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifest, nil
		}
		var job struct {
			Verb   string `json:"verb"`
			Params Notice `json:"params"`
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		who := person.Owner.ID
		if p, ok := person.From(ctx); ok {
			who = p.ID
		}
		switch job.Verb {
		case "notice.tell":
			if err := b.tell(who, job.Params); err != nil {
				return nil, err
			}
			if b.Also != nil {
				b.Also(ctx, job.Params.Title, job.Params.Text)
			}
			return []byte("{}"), nil
		case "notice.list":
			return json.Marshal(map[string]any{"notices": b.list(who)})
		case "notice.clear":
			return []byte("{}"), b.clear(who, job.Params.ID)
		}
		return nil, fmt.Errorf("notice: no verb %s", job.Verb)
	}
}

func (b *Board) tell(who string, n Notice) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	now := time.Now
	if b.Now != nil {
		now = b.Now
	}
	id := make([]byte, 6)
	rand.Read(id)
	n.ID, n.At = hex.EncodeToString(id), now().UTC().Format(time.RFC3339)
	list := append([]Notice{n}, b.by[who]...)
	if len(list) > max {
		list = list[:max]
	}
	b.by[who] = list
	return b.save()
}

func (b *Board) list(who string) []Notice {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	return append([]Notice{}, b.by[who]...)
}

func (b *Board) clear(who, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	b.by[who] = slices.DeleteFunc(b.by[who], func(n Notice) bool { return n.ID == id })
	return b.save()
}

func (b *Board) file() string { return filepath.Join(b.Dir, "notices.json") }

// load reads the kept board once; a missing or unreadable file is an empty board.
func (b *Board) load() {
	if b.loaded {
		return
	}
	b.loaded, b.by = true, map[string][]Notice{}
	if b.Dir == "" {
		return
	}
	if raw, err := os.ReadFile(b.file()); err == nil {
		json.Unmarshal(raw, &b.by)
	}
}

func (b *Board) save() error {
	if b.Dir == "" {
		return nil
	}
	raw, err := json.Marshal(b.by)
	if err != nil {
		return err
	}
	tmp := b.file() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.file())
}
