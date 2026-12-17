package wizard

// Breakpoint grid and panel geometry for the redesigned Umbra Setup TUI.
//
// Every screen draws into the two rectangles returned by layoutFor(w, h) from one table:
//   - 80 cols  (compact):  L = 46 cols, R = 31 cols (x=1..46, gutter 47, x=48..78, right margin 79)
//   - 100 cols (standard): L = 54 cols, R = 43 cols (x=1..54, gutter 55, x=56..98, right margin 99)
//   - 120 cols (wide):     L = 68 cols, R = 49 cols (x=1..68, gutter 69, x=70..118, right margin 119)
//
// Row skeleton:
//   - Standard/Wide/Fullscreen (h >= 28):
//       row 0:        bg top breathing margin (never overlaps Windows Terminal tabs)
//       rows 1..3:    single unified 3-row surface header band (wordmark + rail + context/step/version)
//       row 4:        bg separator
//       rows 5..h-4:  left main panel (L) and right side panel (R), height = h - 8
//       rows h-3..h-2: 2-line status banner slot (bg)
//       row h-1:      keybinding footer (surface fill)
//   - Compact (h < 28, e.g. 80x24 / 1/4 screen):
//       row 0:        bg top breathing margin
//       row 1:        single unified 1-row surface header bar (wordmark + rail + count)
//       row 2:        bg separator
//       rows 3..h-4:  left/right panels, height = h - 6
//       rows h-3..h-2: 2-line status banner slot (bg)
//       row h-1:      keybinding footer (surface fill)

// SizeClass identifies the active responsive breakpoint.
type SizeClass string

const (
	SizeCompact  SizeClass = "compact"
	SizeStandard SizeClass = "standard"
	SizeWide     SizeClass = "wide"
)

// Rect describes one panel rectangle and its inner content coordinates.
type Rect struct {
	X, Y, W, H int
	CX, CW     int // content X (X+3) and content width (W-6)
}

// Layout holds the computed breakpoint class and both panel rectangles for a terminal size.
type Layout struct {
	Size       SizeClass
	Width      int
	Height     int
	TallHeader bool // true when h >= 28 (3-row surface header band + top/bottom bg margins)
	PanelY     int  // top row of the two panels (5 for tall header, 3 for compact)
	L          Rect
	R          Rect
	SlotY      int // first row of the 2-line status banner slot (h - 3)
	Footer     int // footer row (h - 1)
}

// breakpointSplits is the single canonical width table: {80: 46/31, 100: 54/43, 120: 68/49}.
var breakpointSplits = map[int][2]int{
	80:  {46, 31},
	100: {54, 43},
	120: {68, 49},
}

// layoutFor returns the deterministic two-panel layout for terminal dimensions w x h.
func layoutFor(w, h int) Layout {
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}
	var cls SizeClass
	var key int
	switch {
	case w >= 120:
		cls, key = SizeWide, 120
	case w >= 100:
		cls, key = SizeStandard, 100
	default:
		cls, key = SizeCompact, 80
	}

	sp := breakpointSplits[key]
	lw, rw := sp[0], sp[1]
	if w > 120 {
		extra := w - 120
		addL := extra * 58 / 100
		lw += addL
		rw += extra - addL
	} else if w < 80 {
		usable := max(24, w-3)
		lw = usable * 58 / 100
		rw = usable - lw
	}

	tallHeader := h >= 28
	panelY := 3
	if tallHeader {
		panelY = 5
	}
	panelH := max(6, h-panelY-3)
	l := Rect{X: 1, Y: panelY, W: lw, H: panelH, CX: 4, CW: max(8, lw-6)}
	r := Rect{X: 2 + lw, Y: panelY, W: rw, H: panelH, CX: 5 + lw, CW: max(8, rw-6)}
	return Layout{
		Size:       cls,
		Width:      w,
		Height:     h,
		TallHeader: tallHeader,
		PanelY:     panelY,
		L:          l,
		R:          r,
		SlotY:      max(panelY+panelH, h-3),
		Footer:     max(panelY+panelH+2, h-1),
	}
}
