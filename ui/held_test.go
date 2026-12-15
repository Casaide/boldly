package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/casaide/boldly/view"
)

// A collection whose keep didn't answer still shows its press, held, saying why: not dropped.
func TestCollectionPressHeldWhenItsKeepIsSlow(t *testing.T) {
	b := collectionPress("watch-list", "Watch list", false, nil, fmt.Errorf("read: %w", context.DeadlineExceeded), "2001", "2001")
	if !b.Disabled || b.Why != "Watch list didn't answer in time" {
		t.Fatalf("held press: %+v", b)
	}
	b = collectionPress("watch-list", "Watch list", true, []string{"2001"}, nil, "2001", "2001")
	if b.Run != "watch-list/remove" || !b.On {
		t.Fatalf("on it: %+v", b)
	}
}

// A held press of a routine shows its reason, not a tick: ✓ is only for done.
func TestHeldRunButtonSaysWhy(t *testing.T) {
	setup(t, false, Options{})
	u := lastUI
	var buf bytes.Buffer
	if err := u.tpl.ExecuteTemplate(&buf, "button", map[string]any{"B": view.Button{Label: "＋ Watch list", Run: "watch-list/add", Disabled: true, Why: "Watch list didn't answer in time"}, "Back": "/"}); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if strings.Contains(got, "✓") || !strings.Contains(got, "answer in time") || !strings.Contains(got, `aria-disabled="true"`) {
		t.Fatalf("held: %s", got)
	}
}

// Opening an item that its source was too slow for says so, and doesn't claim it is gone.
func TestItemTroubleSaysWhy(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("media.get: %w", context.DeadlineExceeded), "Couldn't open it: Jellyfin didn't answer in time. Try again."},
		{fmt.Errorf("media.get: %w", context.Canceled), "Couldn't open it: Jellyfin didn't answer in time. Try again."},
		{errors.New("media.get: no item 99"), "Couldn't open it (media.get: no item 99); showing the whole list."},
	}
	for _, c := range cases {
		if got := itemTrouble(c.err, "Jellyfin"); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}
