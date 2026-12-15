package person

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Link is a person's own account in a source, linked by them: who they are there, and the
// token that acts as them. The token is a secret; the password it was traded for is never kept.
type Link struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Token string `json:"token"`
}

// ErrRelink is a linked account the source no longer accepts: the person links it again.
var ErrRelink = errors.New("the linked account was refused: link it again")

// ErrNotLinked is a source that works only as the person's own account, which they haven't
// linked yet (a Boldly with no server key for it, such as the phone's).
var ErrNotLinked = errors.New("link your account first")

// ErrLogin is a username and password the source does not accept.
var ErrLogin = errors.New("that username and password were not accepted")

// Links keeps everyone's linked accounts in one private file (0600), outside the repository.
type Links struct {
	Path string

	mu sync.Mutex
}

// Of is the person's linked accounts, by source.
func (l *Links) Of(id string) (map[string]Link, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all, err := l.read()
	return all[id], err
}

// Set links (or, with a zero Link, unlinks) a person's account in source.
func (l *Links) Set(id, source string, link Link) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	all, err := l.read()
	if err != nil {
		return err
	}
	if all[id] == nil {
		all[id] = map[string]Link{}
	}
	if link == (Link{}) {
		delete(all[id], source)
	} else {
		all[id][source] = link
	}
	b, err := json.MarshalIndent(all, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return err
	}
	tmp := l.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.Path)
}

func (l *Links) read() (map[string]map[string]Link, error) {
	all := map[string]map[string]Link{}
	b, err := os.ReadFile(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, fmt.Errorf("links: %w", err)
	}
	return all, nil
}

// Token is the token of whoever ctx carries in source, if they linked one.
func Token(ctx context.Context, source string) string {
	p, _ := From(ctx)
	return p.Linked[source].Token
}
