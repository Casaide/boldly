package term

import (
	"image/color"
	"io"
	"sync"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// CVT is the Screen on Charm's cvt (pure Go).
type CVT struct {
	mu    sync.Mutex
	e     *cvt.Emulator
	title string
}

func NewCVT(cols, rows, scrollback int) *CVT {
	s := &CVT{e: cvt.NewEmulator(cols, rows)}
	s.e.SetScrollbackSize(scrollback)
	s.e.SetCallbacks(cvt.Callbacks{Title: func(t string) { s.title = t }})
	return s
}

func (s *CVT) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.e.Write(p)
}

func (s *CVT) Replies() io.Reader { return s.e }

func (s *CVT) Resize(cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.e.Resize(cols, rows)
}

func (s *CVT) Size() (int, int) { return s.e.Width(), s.e.Height() }

func (s *CVT) Lines() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.e.IsAltScreen() {
		return s.e.Height()
	}
	return s.e.ScrollbackLen() + s.e.Height()
}

func (s *CVT) Row(y int, cells []Cell) []Cell {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.e.Width()
	sb := 0
	if !s.e.IsAltScreen() {
		sb = s.e.ScrollbackLen()
	}
	cells = cells[:0]
	for x := 0; x < w; x++ {
		var c *uv.Cell
		if y < sb {
			c = s.e.ScrollbackCellAt(x, y)
		} else {
			c = s.e.CellAt(x, y-sb)
		}
		cells = append(cells, cell(c))
	}
	return cells
}

func (s *CVT) Cursor() (int, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.e.CursorPosition()
	sb := 0
	if !s.e.IsAltScreen() {
		sb = s.e.ScrollbackLen()
	}
	return p.X, p.Y + sb, !s.e.CursorHidden()
}

func (s *CVT) AltScreen() bool { return s.e.IsAltScreen() }
func (s *CVT) Title() string   { return s.title }

func cell(c *uv.Cell) Cell {
	if c == nil {
		return Cell{Width: 1}
	}
	o := Cell{Text: c.Content, Width: uint8(c.Width), Fg: colour(c.Style.Fg), Bg: colour(c.Style.Bg)}
	if o.Text == " " {
		o.Text = ""
	}
	a := c.Style.Attrs
	if a&uv.AttrBold != 0 {
		o.Attrs |= Bold
	}
	if a&uv.AttrFaint != 0 {
		o.Attrs |= Faint
	}
	if a&uv.AttrItalic != 0 {
		o.Attrs |= Italic
	}
	if a&uv.AttrReverse != 0 {
		o.Attrs |= Reverse
	}
	if a&uv.AttrStrikethrough != 0 {
		o.Attrs |= Strike
	}
	if c.Style.Underline != uv.UnderlineStyleNone {
		o.Attrs |= Underline
	}
	if c.Link.URL != "" {
		o.Attrs |= Link
	}
	return o
}

func colour(c color.Color) Colour {
	switch v := c.(type) {
	case nil:
		return Default
	case ansi.BasicColor:
		return Indexed | Colour(v)
	case ansi.IndexedColor:
		return Indexed | Colour(v)
	default:
		r, g, b, _ := v.RGBA()
		return RGB | Colour(r>>8)<<16 | Colour(g>>8)<<8 | Colour(b>>8)
	}
}
