//go:build ghostty

package term

/*
#cgo LDFLAGS: -lghostty-vt
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <ghostty/vt.h>

extern void btGhosttyReply(uintptr_t id, uint8_t *data, size_t len);

static void bt_write_pty(GhosttyTerminal t, void *ud, const uint8_t *data, size_t len) {
	btGhosttyReply((uintptr_t)ud, (uint8_t *)data, len);
}

static GhosttyTerminal bt_new(uint16_t cols, uint16_t rows, uintptr_t id, size_t scrollback) {
	GhosttyTerminal t = NULL;
	if (ghostty_terminal_new(NULL, &t, cols, rows) != GHOSTTY_SUCCESS) return NULL;
	ghostty_terminal_set(t, GHOSTTY_TERMINAL_OPT_USERDATA, (void *)id);
	ghostty_terminal_set(t, GHOSTTY_TERMINAL_OPT_WRITE_PTY, (void *)bt_write_pty);
	ghostty_terminal_set(t, GHOSTTY_TERMINAL_OPT_SCROLLBACK_MAX_LINES, &scrollback);
	return t;
}

static uint32_t bt_colour(GhosttyStyleColor c) {
	switch (c.tag) {
	case GHOSTTY_STYLE_COLOR_PALETTE: return (1u << 24) | c.value.palette;
	case GHOSTTY_STYLE_COLOR_RGB: return (2u << 24) | ((uint32_t)c.value.rgb.r << 16) | ((uint32_t)c.value.rgb.g << 8) | c.value.rgb.b;
	default: return 0;
	}
}

// One row (screen coordinates: scrollback then active), 5 values a cell:
// first code point, code point count, fg, bg, attrs | width << 8.
static int bt_row(GhosttyTerminal t, uint32_t y, uint16_t cols, uint32_t *out) {
	for (uint16_t x = 0; x < cols; x++) {
		uint32_t *o = out + x * 5;
		memset(o, 0, 5 * sizeof(uint32_t));
		GhosttyGridRef ref = {0};
		GhosttyPoint p = {.tag = GHOSTTY_POINT_TAG_SCREEN, .value = {.coordinate = {.x = x, .y = y}}};
		if (ghostty_terminal_grid_ref(t, p, &ref) != GHOSTTY_SUCCESS) { o[4] = 1 << 8; continue; }
		GhosttyCell cell;
		ghostty_grid_ref_cell(&ref, &cell);
		GhosttyCellWide wide = GHOSTTY_CELL_WIDE_NARROW;
		ghostty_cell_get(cell, GHOSTTY_CELL_DATA_WIDE, &wide);
		uint32_t width = wide == GHOSTTY_CELL_WIDE_WIDE ? 2 : (wide == GHOSTTY_CELL_WIDE_NARROW ? 1 : 0);
		uint32_t cps[8]; size_t n = 0;
		if (ghostty_grid_ref_graphemes(&ref, cps, 8, &n) == GHOSTTY_SUCCESS && n > 0) { o[0] = cps[0]; o[1] = n; }
		GhosttyStyle st;
		ghostty_style_default(&st);
		ghostty_grid_ref_style(&ref, &st);
		o[2] = bt_colour(st.fg_color);
		o[3] = bt_colour(st.bg_color);
		uint32_t a = 0;
		if (st.flags & GHOSTTY_STYLE_FLAG_BOLD) a |= 1;
		if (st.flags & GHOSTTY_STYLE_FLAG_FAINT) a |= 2;
		if (st.flags & GHOSTTY_STYLE_FLAG_ITALIC) a |= 4;
		if (GHOSTTY_STYLE_UNDERLINE(st) != 0) a |= 8;
		if (st.flags & GHOSTTY_STYLE_FLAG_BLINK) a |= 16;
		if (st.flags & GHOSTTY_STYLE_FLAG_INVERSE) a |= 32;
		if (st.flags & GHOSTTY_STYLE_FLAG_STRIKETHROUGH) a |= 64;
		bool link = false;
		ghostty_cell_get(cell, GHOSTTY_CELL_DATA_HAS_HYPERLINK, &link);
		if (link) a |= 128;
		o[4] = a | (width << 8);
	}
	return cols;
}

static int bt_graphemes(GhosttyTerminal t, uint16_t x, uint32_t y, uint32_t *buf, size_t cap) {
	GhosttyGridRef ref = {0};
	GhosttyPoint p = {.tag = GHOSTTY_POINT_TAG_SCREEN, .value = {.coordinate = {.x = x, .y = y}}};
	if (ghostty_terminal_grid_ref(t, p, &ref) != GHOSTTY_SUCCESS) return 0;
	size_t n = 0;
	if (ghostty_grid_ref_graphemes(&ref, buf, cap, &n) != GHOSTTY_SUCCESS) return 0;
	return (int)n;
}

static uint16_t bt_u16(GhosttyTerminal t, GhosttyTerminalData d) { uint16_t v = 0; ghostty_terminal_get(t, d, &v); return v; }
static size_t bt_size(GhosttyTerminal t, GhosttyTerminalData d) { size_t v = 0; ghostty_terminal_get(t, d, &v); return v; }
static bool bt_bool(GhosttyTerminal t, GhosttyTerminalData d) { bool v = false; ghostty_terminal_get(t, d, &v); return v; }
static int bt_alt(GhosttyTerminal t) { GhosttyTerminalScreen s = GHOSTTY_TERMINAL_SCREEN_PRIMARY; ghostty_terminal_get(t, GHOSTTY_TERMINAL_DATA_ACTIVE_SCREEN, &s); return s == GHOSTTY_TERMINAL_SCREEN_ALTERNATE; }
static GhosttyString bt_title(GhosttyTerminal t) { GhosttyString s = {0}; ghostty_terminal_get(t, GHOSTTY_TERMINAL_DATA_TITLE, &s); return s; }
*/
import "C"

import (
	"io"
	"sync"
	"unsafe"
)

// Ghostty is the Screen on Ghostty's libghostty-vt (MIT, C ABI 1.0).
type Ghostty struct {
	mu   sync.Mutex
	t    C.GhosttyTerminal
	id   uintptr
	cols int
	rows int
	buf  []C.uint32_t
	pr   *io.PipeReader
	pw   *io.PipeWriter
}

var (
	ghosttyMu   sync.Mutex
	ghosttyByID = map[uintptr]*Ghostty{}
	ghosttyNext uintptr
)

//export btGhosttyReply
func btGhosttyReply(id C.uintptr_t, data *C.uint8_t, n C.size_t) {
	ghosttyMu.Lock()
	g := ghosttyByID[uintptr(id)]
	ghosttyMu.Unlock()
	if g != nil {
		b := C.GoBytes(unsafe.Pointer(data), C.int(n))
		go g.pw.Write(b) // never block the parser
	}
}

func NewGhostty(cols, rows, scrollback int) *Ghostty {
	ghosttyMu.Lock()
	ghosttyNext++
	g := &Ghostty{id: ghosttyNext, cols: cols, rows: rows}
	ghosttyByID[g.id] = g
	ghosttyMu.Unlock()
	g.pr, g.pw = io.Pipe()
	g.t = C.bt_new(C.uint16_t(cols), C.uint16_t(rows), C.uintptr_t(g.id), C.size_t(scrollback))
	return g
}

func (g *Ghostty) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	C.ghostty_terminal_vt_write(g.t, (*C.uint8_t)(unsafe.Pointer(&p[0])), C.size_t(len(p)))
	return len(p), nil
}

func (g *Ghostty) Replies() io.Reader { return g.pr }

func (g *Ghostty) Resize(cols, rows int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	C.ghostty_terminal_resize(g.t, C.uint16_t(cols), C.uint16_t(rows), 0, 0)
	g.cols, g.rows = cols, rows
}

func (g *Ghostty) Size() (int, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cols, g.rows
}

func (g *Ghostty) Lines() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return int(C.bt_size(g.t, C.GHOSTTY_TERMINAL_DATA_TOTAL_ROWS))
}

func (g *Ghostty) Row(y int, cells []Cell) []Cell {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.buf) < g.cols*5 {
		g.buf = make([]C.uint32_t, g.cols*5)
	}
	C.bt_row(g.t, C.uint32_t(y), C.uint16_t(g.cols), &g.buf[0])
	cells = cells[:0]
	var cps [8]C.uint32_t
	for x := 0; x < g.cols; x++ {
		o := g.buf[x*5 : x*5+5]
		c := Cell{Width: uint8(o[4] >> 8), Fg: Colour(o[2]), Bg: Colour(o[3]), Attrs: Attrs(o[4] & 0xff)}
		switch {
		case o[1] == 1 && o[0] != ' ':
			c.Text = string(rune(o[0]))
		case o[1] > 1:
			n := C.bt_graphemes(g.t, C.uint16_t(x), C.uint32_t(y), &cps[0], 8)
			r := make([]rune, n)
			for i := range r {
				r[i] = rune(cps[i])
			}
			c.Text = string(r)
		}
		cells = append(cells, c)
	}
	return cells
}

func (g *Ghostty) Cursor() (int, int, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	x := int(C.bt_u16(g.t, C.GHOSTTY_TERMINAL_DATA_CURSOR_X))
	y := int(C.bt_u16(g.t, C.GHOSTTY_TERMINAL_DATA_CURSOR_Y))
	sb := int(C.bt_size(g.t, C.GHOSTTY_TERMINAL_DATA_SCROLLBACK_ROWS))
	return x, y + sb, bool(C.bt_bool(g.t, C.GHOSTTY_TERMINAL_DATA_CURSOR_VISIBLE))
}

func (g *Ghostty) AltScreen() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return C.bt_alt(g.t) != 0
}

func (g *Ghostty) Title() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := C.bt_title(g.t)
	if s.len == 0 {
		return ""
	}
	return C.GoStringN((*C.char)(unsafe.Pointer(s.ptr)), C.int(s.len))
}
