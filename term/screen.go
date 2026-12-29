// Package term runs a program in a pseudo terminal and keeps its screen, so
// any interface on Boldly can show it, or read it and offer something better.
//
// The screen sits behind one small interface so the engine can be swapped:
// Charm's cvt today, Ghostty's libghostty-vt once it builds here.
package term

import "io"

// Screen is a terminal engine: bytes from the program in, cells out.
type Screen interface {
	io.Writer
	// Replies are bytes the engine answers on the program's behalf
	// (device attributes, cursor reports). They go back to the program.
	Replies() io.Reader
	Resize(cols, rows int)
	Size() (cols, rows int)
	// Lines counts the rows a host can show: scrollback, then the screen.
	// Row Lines()-Size().rows is the screen's first row.
	Lines() int
	// Row fills cells with row y (0 is the oldest scrollback line).
	Row(y int, cells []Cell) []Cell
	Cursor() (x, y int, visible bool)
	AltScreen() bool
	Title() string
}

// Cell is one grid position. Colours are Colour values.
type Cell struct {
	Text  string // one grapheme cluster, "" when blank
	Width uint8  // 0 for the right half of a wide cell
	Fg    Colour
	Bg    Colour
	Attrs Attrs
}

// Colour is 0 for the default, Indexed|n for palette entry n (0..255), or
// RGB|0xRRGGBB for a true colour. The host maps palette entries to its theme.
type Colour uint32

const (
	Default Colour = 0
	Indexed Colour = 1 << 24
	RGB     Colour = 2 << 24
)

type Attrs uint8

const (
	Bold Attrs = 1 << iota
	Faint
	Italic
	Underline
	Blink
	Reverse
	Strike
	Link
)
