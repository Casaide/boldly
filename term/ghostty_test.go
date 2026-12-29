//go:build ghostty

package term

import (
	"strings"
	"testing"
)

func text(s Screen, y int) string {
	c, _ := s.Size()
	row := make([]Cell, c)
	s.Row(y, row)
	var b strings.Builder
	for _, x := range row {
		if x.Text == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(x.Text)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// Ghostty and cvt must agree on what the screen shows.
func TestGhosttyMatchesCVT(t *testing.T) {
	in := "hello \033[1;31mred\033[0m wörld 漢字\r\nline two\r\n\033[2;3Hmoved\033]0;my title\007\r\n" + strings.Repeat("x\r\n", 20)
	g, c := NewGhostty(30, 8, 100), NewCVT(30, 8, 100)
	g.Write([]byte(in))
	c.Write([]byte(in))
	if g.Lines() != c.Lines() {
		t.Fatalf("lines: ghostty %d, cvt %d", g.Lines(), c.Lines())
	}
	for y := 0; y < c.Lines(); y++ {
		if a, b := text(g, y), text(c, y); a != b {
			t.Errorf("row %d: ghostty %q, cvt %q", y, a, b)
		}
	}
	gx, gy, _ := g.Cursor()
	cx, cy, _ := c.Cursor()
	if gx != cx || gy != cy {
		t.Errorf("cursor: ghostty %d,%d cvt %d,%d", gx, gy, cx, cy)
	}
	if g.Title() != "my title" {
		t.Errorf("title %q", g.Title())
	}
	row := make([]Cell, 30)
	g.Row(0, row)
	if row[6].Fg != Indexed|1 || row[6].Attrs&Bold == 0 {
		t.Errorf("red bold cell: %+v", row[6])
	}
	g.Resize(20, 6)
	if cols, rows := g.Size(); cols != 20 || rows != 6 {
		t.Errorf("size %d %d", cols, rows)
	}
}
