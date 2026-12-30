// Package palette provides Lip Gloss v2 styles, pure color mixing, truecolor/ANSI-16/none
// color profiles, the 6-level status language, flowing Corona and counter-flowing Tide panel
// borders, wordmark light-sweep, and progress bars matching brand/tokens/umbra.json
// (ADR 0025, ADR 0050).
package palette

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// ShineFrames is the number of frames in one corona light-sweep across the wordmark.
const ShineFrames = 20

const shineHalf = 2

// ColorProfile describes the terminal's color capability.
type ColorProfile string

const (
	ProfileTrueColor ColorProfile = "truecolor"
	ProfileANSI16    ColorProfile = "ansi16"
	ProfileNone      ColorProfile = "none"
)

// DetectProfile resolves the active color profile from environment variables.
func DetectProfile(getenv func(string) string) ColorProfile {
	if getenv == nil {
		return ProfileTrueColor
	}
	if forced := strings.ToLower(strings.TrimSpace(getenv("UMBRA_COLOR_PROFILE"))); forced != "" {
		switch forced {
		case "none", "no-color":
			return ProfileNone
		case "ansi16", "16":
			return ProfileANSI16
		case "truecolor", "24bit":
			return ProfileTrueColor
		}
	}
	if getenv("NO_COLOR") != "" || strings.EqualFold(strings.TrimSpace(getenv("TERM")), "dumb") {
		return ProfileNone
	}
	ct := strings.ToLower(strings.TrimSpace(getenv("COLORTERM")))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") || getenv("WT_SESSION") != "" {
		return ProfileTrueColor
	}
	term := strings.ToLower(strings.TrimSpace(getenv("TERM")))
	if term == "ansi" || term == "vt100" || term == "linux" {
		return ProfileANSI16
	}
	return ProfileTrueColor
}

// StatusLevel enumerates the 6-level Umbra status language.
type StatusLevel string

const (
	StatusOK    StatusLevel = "ok"
	StatusInfo  StatusLevel = "info"
	StatusWarn  StatusLevel = "warn"
	StatusError StatusLevel = "error"
	StatusRun   StatusLevel = "run"
	StatusSkip  StatusLevel = "skip"
)

type statusSpec struct {
	glyph string
	word  string
}

var statusTable = map[StatusLevel]statusSpec{
	StatusOK:    {glyph: "✓", word: "DONE"},
	StatusInfo:  {glyph: "i", word: "NOTE"},
	StatusWarn:  {glyph: "!", word: "CHECK"},
	StatusError: {glyph: "✕", word: "FAILED"},
	StatusRun:   {glyph: "◐", word: "RUNNING"},
	StatusSkip:  {glyph: "–", word: "UNCHANGED"},
}

// PanelKind selects the border geometry and gradient direction for a panel.
type PanelKind int

const (
	PanelMain  PanelKind = iota // heavy border, flowing Corona gradient
	PanelSide                   // light border, counter-flowing Tide gradient
	PanelError                  // heavy border, solid error role
)

// Styles holds the resolved Lip Gloss styles and raw hex tokens for one theme variant and profile.
type Styles struct {
	Variant    umbra.ThemeVariant
	Profile    ColorProfile
	Bg         string
	Surface    string
	Border     string
	Fg         string
	FgMuted    string
	Accent     string
	Accent2    string
	Info       string
	WarnHex    string
	OKCol      string
	ErrCol     string
	Link       string
	CoronaHex  [3]string
	Canvas     lipgloss.Style
	SurfaceBg  lipgloss.Style
	Card       lipgloss.Style
	Title      lipgloss.Style
	Subtitle   lipgloss.Style
	Selected   lipgloss.Style
	SelectedBg lipgloss.Style
	Normal     lipgloss.Style
	Muted      lipgloss.Style
	InfoStyle  lipgloss.Style
	OK         lipgloss.Style
	Warn       lipgloss.Style
	Error      lipgloss.Style
	LinkStyle  lipgloss.Style
	StepOn     lipgloss.Style
	StepDone   lipgloss.Style
	StepOff    lipgloss.Style
	Rule       lipgloss.Style
	FooterKey  lipgloss.Style
	FooterDesc lipgloss.Style
	Badge      lipgloss.Style
}

// For builds Lip Gloss v2 styles for the requested Umbra theme variant using the detected profile.
func For(v umbra.ThemeVariant) Styles {
	return ForProfile(v, DetectProfile(os.Getenv))
}

// ForProfile builds Lip Gloss v2 styles for a specific theme variant and color profile.
func ForProfile(v umbra.ThemeVariant, prof ColorProfile) Styles {
	if prof == "" {
		prof = ProfileTrueColor
	}
	var bg, surface, border, fg, fgMuted, accent, accent2, info, warn, okCol, errCol, link string
	var corona [3]string

	switch v {
	case umbra.ThemeVoid:
		bg, surface, border = "#07060D", "#0E0B1A", "#241E3D"
		fg, fgMuted = "#E8E4F7", "#8A84A8"
		accent, accent2, info = "#8F73FF", "#FF4FAE", "#2BE4FF"
		okCol, warn, errCol, link = "#3DF5A0", "#FFC857", "#FF5C7A", "#6C9BFF"
		corona = [3]string{"#8F73FF", "#FF4FAE", "#FFC857"}
	case umbra.ThemeLux:
		bg, surface, border = "#F7F5FE", "#EAE7F8", "#D2CDE4"
		fg, fgMuted = "#171329", "#6A6486"
		accent, accent2, info = "#7050D9", "#C90080", "#027382"
		okCol, warn, errCol, link = "#067849", "#886305", "#C7214D", "#3A65C3"
		corona = [3]string{"#7050D9", "#C90080", "#886305"}
	default:
		v = umbra.ThemeUmbra
		bg, surface, border = "#0E0B1A", "#171329", "#241E3D"
		fg, fgMuted = "#E8E4F7", "#8A84A8"
		accent, accent2, info = "#8F73FF", "#FF4FAE", "#2BE4FF"
		okCol, warn, errCol, link = "#3DF5A0", "#FFC857", "#FF5C7A", "#6C9BFF"
		corona = [3]string{"#8F73FF", "#FF4FAE", "#FFC857"}
	}

	if prof == ProfileANSI16 {
		if v == umbra.ThemeLux {
			accent, accent2, info = "#A626A4", "#C0168C", "#0184BC"
			okCol, warn, errCol, link = "#50A14F", "#986801", "#E45649", "#4078F2"
			fgMuted, border, surface = "#696C77", "#A0A1A7", bg
		} else {
			accent, accent2, info = "#C678DD", "#FF79C6", "#56B6C2"
			okCol, warn, errCol, link = "#98C379", "#E5C07B", "#E06C75", "#61AFEF"
			fgMuted, border, surface = "#7F848E", "#5C6370", bg
		}
		corona = [3]string{accent, accent, accent}
	}

	st := Styles{
		Variant:   v,
		Profile:   prof,
		Bg:        bg,
		Surface:   surface,
		Border:    border,
		Fg:        fg,
		FgMuted:   fgMuted,
		Accent:    accent,
		Accent2:   accent2,
		Info:      info,
		WarnHex:   warn,
		OKCol:     okCol,
		ErrCol:    errCol,
		Link:      link,
		CoronaHex: corona,
	}
	return st.buildLipgloss()
}

func (st Styles) buildLipgloss() Styles {
	if st.Profile == ProfileNone {
		plain := lipgloss.NewStyle()
		bold := lipgloss.NewStyle().Bold(true)
		st.Canvas = plain
		st.SurfaceBg = plain
		st.Card = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
		st.Title = bold
		st.Subtitle = plain
		st.Selected = bold
		st.SelectedBg = bold
		st.Normal = plain
		st.Muted = plain
		st.InfoStyle = plain
		st.OK = bold
		st.Warn = bold
		st.Error = bold
		st.LinkStyle = plain.Underline(true)
		st.StepOn = bold
		st.StepDone = plain
		st.StepOff = plain
		st.Rule = plain
		st.FooterKey = bold
		st.FooterDesc = plain
		st.Badge = bold
		return st
	}

	bgC := lipgloss.Color(st.Bg)
	surfC := lipgloss.Color(st.Surface)
	borderC := lipgloss.Color(st.Border)
	fgC := lipgloss.Color(st.Fg)
	mutedC := lipgloss.Color(st.FgMuted)
	accentC := lipgloss.Color(st.Accent)

	st.Canvas = lipgloss.NewStyle().Background(bgC).Foreground(fgC)
	st.SurfaceBg = lipgloss.NewStyle().Background(surfC).Foreground(fgC)
	st.Card = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderC).
		Background(surfC).
		Foreground(fgC).
		Padding(0, 1)
	st.Title = lipgloss.NewStyle().Bold(true).Foreground(fgC).Background(surfC)
	st.Subtitle = lipgloss.NewStyle().Foreground(mutedC).Background(bgC)
	st.Selected = lipgloss.NewStyle().Bold(true).Foreground(accentC).Background(surfC)
	st.SelectedBg = lipgloss.NewStyle().Foreground(fgC).Background(borderC)
	st.Normal = lipgloss.NewStyle().Foreground(fgC).Background(surfC)
	st.Muted = lipgloss.NewStyle().Foreground(mutedC).Background(surfC)
	st.InfoStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(st.Info)).Background(surfC)
	st.OK = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.OKCol)).Background(surfC)
	st.Warn = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.WarnHex)).Background(surfC)
	st.Error = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.ErrCol)).Background(surfC)
	st.LinkStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(st.Link)).Background(surfC)
	st.StepOn = lipgloss.NewStyle().Bold(true).Foreground(fgC).Background(bgC)
	st.StepDone = lipgloss.NewStyle().Foreground(lipgloss.Color(st.OKCol)).Background(bgC)
	st.StepOff = lipgloss.NewStyle().Foreground(mutedC).Background(bgC)
	st.Rule = lipgloss.NewStyle().Foreground(borderC).Background(bgC)
	st.FooterKey = lipgloss.NewStyle().Bold(true).Foreground(accentC).Background(surfC)
	st.FooterDesc = lipgloss.NewStyle().Foreground(mutedC).Background(surfC)
	st.Badge = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.Info)).Background(borderC).Padding(0, 1)
	return st
}

// Mix blends hex color a toward hex color b by factor f in [0, 1].
// It is a pure helper so no hex math or literals exist outside package palette.
func Mix(a, b string, f float64) string {
	if f <= 0 {
		return a
	}
	if f >= 1 {
		return b
	}
	ca := parseHex(a)
	cb := parseHex(b)
	rgb := lerpRGB(ca, cb, f)
	return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2])
}

// Blend returns a copy of st whose foreground and accent colors are interpolated from st.Bg
// by factor alpha in [0, 1] (used for the 3-frame screen-change transition).
func (st Styles) Blend(alpha float64) Styles {
	if st.Profile == ProfileNone || alpha >= 1 {
		return st
	}
	if alpha < 0 {
		alpha = 0
	}
	out := st
	out.Surface = Mix(st.Bg, st.Surface, alpha)
	out.Border = Mix(st.Bg, st.Border, alpha)
	out.Fg = Mix(st.Bg, st.Fg, alpha)
	out.FgMuted = Mix(st.Bg, st.FgMuted, alpha)
	out.Accent = Mix(st.Bg, st.Accent, alpha)
	out.Accent2 = Mix(st.Bg, st.Accent2, alpha)
	out.Info = Mix(st.Bg, st.Info, alpha)
	out.WarnHex = Mix(st.Bg, st.WarnHex, alpha)
	out.OKCol = Mix(st.Bg, st.OKCol, alpha)
	out.ErrCol = Mix(st.Bg, st.ErrCol, alpha)
	out.Link = Mix(st.Bg, st.Link, alpha)
	for i := range out.CoronaHex {
		out.CoronaHex[i] = Mix(st.Bg, st.CoronaHex[i], alpha)
	}
	return out.buildLipgloss()
}

// Corona returns a color on the 3-stop cyclic Corona gradient for f in [0, 1).
func (st Styles) Corona(f float64) string {
	if st.Profile == ProfileNone {
		return st.Fg
	}
	if st.Profile == ProfileANSI16 {
		return st.Accent
	}
	f = math.Mod(math.Mod(f, 1)+1, 1)
	s := f * 3
	i := int(math.Floor(s))
	return Mix(st.CoronaHex[i%3], st.CoronaHex[(i+1)%3], s-float64(i))
}

// Tide returns a color on the cooler counter-flowing side-panel gradient (info -> link -> accent
// dimmed 40% toward border; info in ANSI-16; fg without color).
func (st Styles) Tide(f float64) string {
	if st.Profile == ProfileNone {
		return st.Fg
	}
	if st.Profile == ProfileANSI16 {
		return st.Info
	}
	stops := [3]string{st.Info, st.Link, st.Accent}
	f = math.Mod(math.Mod(f, 1)+1, 1)
	s := f * 3
	i := int(math.Floor(s))
	base := Mix(stops[i%3], stops[(i+1)%3], s-float64(i))
	return Mix(base, st.Border, 0.4)
}

// RoleColor maps a semantic role name ("ok", "info", "warn", "error", "fgMuted", "accent", etc.)
// to its resolved hex string for the active theme and color profile.
func (st Styles) RoleColor(role string) string {
	switch role {
	case "ok":
		return st.OKCol
	case "info":
		return st.Info
	case "warn":
		return st.WarnHex
	case "error":
		return st.ErrCol
	case "accent":
		return st.Accent
	case "accent2":
		return st.Accent2
	case "link":
		return st.Link
	case "fgMuted":
		return st.FgMuted
	case "border":
		return st.Border
	case "surface":
		return st.Surface
	case "bg":
		return st.Bg
	default:
		if strings.HasPrefix(role, "#") {
			if st.Profile == ProfileNone {
				return st.Fg
			}
			if st.Profile == ProfileANSI16 {
				return st.Link
			}
			return role
		}
		return st.Fg
	}
}

func (st Styles) levelRole(lv StatusLevel) string {
	switch lv {
	case StatusOK:
		return "ok"
	case StatusInfo, StatusRun:
		return "info"
	case StatusWarn:
		return "warn"
	case StatusError:
		return "error"
	default:
		return "fgMuted"
	}
}

// Style returns a Lip Gloss style with foreground role and background role (empty uses surface).
func (st Styles) Style(fgRole, bgRole string, bold bool) lipgloss.Style {
	s := lipgloss.NewStyle()
	if bold {
		s = s.Bold(true)
	}
	if st.Profile == ProfileNone {
		return s
	}
	if fgRole != "" {
		s = s.Foreground(lipgloss.Color(st.RoleColor(fgRole)))
	}
	if bgRole != "" {
		s = s.Background(lipgloss.Color(st.RoleColor(bgRole)))
	}
	return s
}

// StatusGlyph renders the status glyph (✓ i ! ✕ ◐ –) on the panel surface.
func (st Styles) StatusGlyph(lv StatusLevel) string {
	return st.StatusGlyphOn(lv, "surface")
}

// StatusGlyphOn renders the status glyph on the given background role ("surface" or "bg").
func (st Styles) StatusGlyphOn(lv StatusLevel, bgRole string) string {
	spec, ok := statusTable[lv]
	if !ok {
		spec = statusTable[StatusInfo]
	}
	return st.Style(st.levelRole(lv), bgRole, true).Render(spec.glyph)
}

// StatusChip renders the reversed status chip (e.g. " ✓ DONE ", " ! CHECK ", " ✕ FAILED "),
// or bracketed text ("[! CHECK]") under ProfileNone.
func (st Styles) StatusChip(lv StatusLevel) string {
	spec, ok := statusTable[lv]
	if !ok {
		spec = statusTable[StatusInfo]
	}
	if st.Profile == ProfileNone {
		return lipgloss.NewStyle().Bold(true).Render("[" + spec.glyph + " " + spec.word + "]")
	}
	fgHex := st.Bg
	if st.Profile == ProfileANSI16 {
		if st.Variant == umbra.ThemeLux {
			fgHex = "#FFFFFF"
		} else {
			fgHex = "#000000"
		}
	}
	bgHex := st.RoleColor(st.levelRole(lv))
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(fgHex)).Background(lipgloss.Color(bgHex)).
		Render(" " + spec.glyph + " " + spec.word + " ")
}

// BrandColor returns the brand accent hex for a distro/target family, keeping all hex tokens
// inside package palette.
func BrandColor(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "ubuntu":
		return "#E95420"
	case "fedora":
		return "#51A2DA"
	case "arch":
		return "#1793D1"
	case "powershell":
		return "#2BE4FF"
	default:
		return "#8F73FF"
	}
}

// Panel draws a flush, zero-padding box of exact dimensions (w x h) with the title embedded
// directly into the top border. Focused panels use PanelMain; unfocused panels use PanelSide.
func (st Styles) Panel(title string, lines []string, w, h int, focused bool, animFrame int) string {
	kind := PanelSide
	if focused {
		kind = PanelMain
	}
	return st.PanelKindBox(kind, title, lines, w, h, animFrame, true)
}

// PanelKindBox renders a panel with one of the three canonical border kinds:
// PanelMain (heavy, flowing Corona), PanelSide (light, counter-flowing Tide), or PanelError
// (heavy, solid error). Perimeter position runs clockwise from top-left, matching the mockup.
func (st Styles) PanelKindBox(kind PanelKind, title string, lines []string, w, h int, animFrame int, motion bool) string {
	if w < 10 {
		w = 10
	}
	if h < 4 {
		h = 4
	}
	innerW := w - 2
	innerH := h - 2

	tl, tr, bl, br, hz, vt := "┌", "┐", "└", "┘", "─", "│"
	if kind != PanelSide {
		tl, tr, bl, br, hz, vt = "┏", "┓", "┗", "┛", "━", "┃"
	}

	per := float64(max(1, 2*(w+h-2)))
	borderColorAt := func(perimIdx int) string {
		f := float64(perimIdx) / per
		switch kind {
		case PanelError:
			return st.ErrCol
		case PanelSide:
			off := 0.0
			if motion && st.Profile != ProfileNone {
				off = -float64(animFrame) * 0.007
			}
			return st.Tide(f + off)
		default:
			off := 0.0
			if motion && st.Profile != ProfileNone {
				off = float64(animFrame) * 0.012
			}
			return st.Corona(f + off)
		}
	}

	paintBorder := func(perimIdx int, ch string) string {
		if st.Profile == ProfileNone {
			return ch
		}
		col := borderColorAt(perimIdx)
		return lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Background(lipgloss.Color(st.Bg)).Render(ch)
	}

	rows := make([]string, 0, h)

	// Top border with inline title at x+2: ┏━ TITLE ━━━━━━━━━┓
	var top strings.Builder
	top.WriteString(paintBorder(0, tl))
	titleText := ""
	if title = strings.Join(strings.Fields(cleanText(title)), " "); title != "" {
		titleText = " " + ansi.Truncate(title, max(1, innerW-4), "…") + " "
	}
	titleFg := "fg"
	titleBold := true
	if kind == PanelSide {
		titleFg = "fgMuted"
		titleBold = false
	}
	titleStyle := st.Style(titleFg, "bg", titleBold)
	x := 1
	if titleText != "" && innerW >= 4 {
		top.WriteString(paintBorder(x, hz))
		x++
		top.WriteString(titleStyle.Render(titleText))
		x += lipgloss.Width(titleText)
	}
	for ; x <= innerW; x++ {
		top.WriteString(paintBorder(x, hz))
	}
	top.WriteString(paintBorder(w-1, tr))
	rows = append(rows, top.String())

	// Body rows (exact innerH rows, exact innerW width on st.Surface).
	lines = CleanLines(lines)
	padRow := st.SurfaceBg
	for rowIdx := 0; rowIdx < innerH; rowIdx++ {
		content := ""
		if rowIdx < len(lines) {
			content = lines[rowIdx]
		}
		content = st.onSurface(truncateVisible(content, innerW))
		// A cut wide glyph leaves the row one cell short, so the padding is measured after it.
		if visW := lipgloss.Width(content); visW < innerW {
			content += padRow.Render(strings.Repeat(" ", innerW-visW))
		}
		rightIdx := w + rowIdx
		leftIdx := 2*(w+h-2) - 1 - rowIdx
		rows = append(rows, paintBorder(leftIdx, vt)+content+paintBorder(rightIdx, vt))
	}

	// Bottom border: ┗━━━━━━━━━━━━━┛ (clockwise indices run right-to-left).
	var bot strings.Builder
	botStart := w + innerH // bottom-right corner
	bot.WriteString(paintBorder(botStart+w-1, bl))
	for x := 1; x <= innerW; x++ {
		bot.WriteString(paintBorder(botStart+(w-1-x), hz))
	}
	bot.WriteString(paintBorder(botStart, br))
	rows = append(rows, bot.String())

	return strings.Join(rows, "\n")
}

// InputBox renders a 3-line rounded input box of exact width w on st.Surface.
func (st Styles) InputBox(value string, w int, borderRole string, showCursor bool) []string {
	if w < 8 {
		w = 8
	}
	inner := w - 2
	bStyle := st.Style(borderRole, "surface", false)
	top := bStyle.Render("╭" + strings.Repeat("─", inner) + "╮")
	bot := bStyle.Render("╰" + strings.Repeat("─", inner) + "╯")

	shown := cleanText(value)
	maxVal := max(1, inner-3)
	if over := lipgloss.Width(shown) - maxVal; over > 0 {
		shown = ansi.TruncateLeft(shown, over, "") // the end, where the person types, stays visible
	}
	cur := ""
	curW := 0
	if showCursor {
		curW = 1
		if st.Profile == ProfileNone {
			cur = "▌"
		} else {
			cur = lipgloss.NewStyle().Foreground(lipgloss.Color(st.Bg)).Background(lipgloss.Color(st.Fg)).Render(" ")
		}
	}
	padR := max(0, inner-1-lipgloss.Width(shown)-curW)
	mid := bStyle.Render("│") +
		st.SurfaceBg.Render(" ") +
		st.Normal.Render(shown) +
		cur +
		st.SurfaceBg.Render(strings.Repeat(" ", padR)) +
		bStyle.Render("│")
	return []string{top, mid, bot}
}

// Sweep renders s with a corona light-sweep at frame (1..ShineFrames) moving left to right
// over the given background role ("surface" or "bg"). Frame <= 0 or > ShineFrames renders still bold text.
func (st Styles) Sweep(s string, frame int) string {
	return st.SweepOn(s, frame, "surface")
}

// SweepOn renders s with a corona light-sweep over bgRole ("surface" or "bg").
func (st Styles) SweepOn(s string, frame int, bgRole string) string {
	base := st.Style("fg", bgRole, true)
	if st.Profile == ProfileNone || frame < 1 || frame > ShineFrames {
		return base.Render(s)
	}
	runes := []rune(s)
	span := len(runes) + 2*shineHalf
	pos := (frame-1)*span/(ShineFrames-1) - shineHalf
	band := gradientSteps(st.CoronaHex, shineHalf+1)

	var b strings.Builder
	for i, r := range runes {
		d := i - pos
		if d < 0 {
			d = -d
		}
		if d > shineHalf || r == ' ' {
			b.WriteString(base.Render(string(r)))
			continue
		}
		c := band[shineHalf-d]
		if d == 0 {
			c = st.Info
		} else if d == 1 {
			c = st.Accent
		}
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c)).Background(lipgloss.Color(st.RoleColor(bgRole))).Render(string(r)))
	}
	return b.String()
}

// ProgressBar renders a corona-gradient progress bar on the panel surface.
// When total > 0 it renders determinate fill (done/total); when total <= 0 it
// renders an animated indeterminate corona pulse wave using pulseFrame.
func (st Styles) ProgressBar(done, total, width, pulseFrame int) string {
	return st.Bar(done, total, width, pulseFrame, true)
}

// Bar renders a progress bar on st.Surface. Without motion or under ProfileNone, determinate
// bars use '#' and '.' as specified by the motion and no-color rules.
func (st Styles) Bar(done, total, width, pulseFrame int, motion bool) string {
	if width < 8 {
		width = 8
	}
	if total > 0 {
		if done < 0 {
			done = 0
		}
		if done > total {
			done = total
		}
		fill := width * done / total
		if st.Profile == ProfileNone || !motion {
			return st.Normal.Render(strings.Repeat("#", fill) + strings.Repeat(".", width-fill))
		}
		surfC := lipgloss.Color(st.Surface)
		trackStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(st.Border)).Background(surfC)
		shift := float64(pulseFrame) * 0.015
		var b strings.Builder
		for i := 0; i < width; i++ {
			if i < fill {
				col := st.Corona(float64(i)/float64(width)*0.66 + shift)
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Background(surfC).Render("█"))
			} else {
				b.WriteString(trackStyle.Render("░"))
			}
		}
		return b.String()
	}

	if st.Profile == ProfileNone || !motion {
		half := width / 2
		return st.Normal.Render(strings.Repeat("#", half) + strings.Repeat(".", width-half))
	}
	surfC := lipgloss.Color(st.Surface)
	trackStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(st.Border)).Background(surfC)
	cols := gradientSteps(st.CoronaHex, width)
	segW := max(4, width/4)
	head := pulseFrame % (width + segW)
	var b strings.Builder
	for i := 0; i < width; i++ {
		if i >= head-segW && i < head {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(cols[i])).Background(surfC).Render("█"))
		} else {
			b.WriteString(trackStyle.Render("░"))
		}
	}
	return b.String()
}

// Swatch renders a colored chip block (██) on the panel surface.
func (st Styles) Swatch(hex string) string {
	if st.Profile == ProfileNone {
		return "[]"
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Background(lipgloss.Color(st.Surface)).Render("██")
}

func truncateVisible(s string, maxW int) string {
	if lipgloss.Width(s) <= maxW {
		return s
	}
	return ansi.Truncate(s, maxW, "")
}

// CleanLines makes lines safe to draw one per row: it splits every "\n", drops carriage returns
// and other control characters, expands tabs and replaces the glyphs whose width depends on the
// font (Nerd Font's private use area), so a row is always as wide as it measures.
func CleanLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		for _, part := range strings.Split(l, "\n") {
			out = append(out, cleanText(part))
		}
	}
	return out
}

func cleanText(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return (r < ' ' && r != '\x1b') || r == 0x7f || isPrivateUse(r) }) < 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("    ")
		case r == '\x1b':
			b.WriteRune(r)
		case r < ' ' || r == 0x7f:
		case r == 0xE0B6:
			b.WriteRune('◖')
		case r == 0xE0B4:
			b.WriteRune('◗')
		case isPrivateUse(r):
			b.WriteByte('*')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isPrivateUse(r rune) bool {
	return (r >= 0xE000 && r <= 0xF8FF) || (r >= 0xF0000 && r <= 0x10FFFD)
}

// onSurface keeps st.Surface behind the whole row: a styled span ends with a reset, which would
// leave the unstyled text after it on the terminal's own background.
func (st Styles) onSurface(s string) string {
	set, _, ok := strings.Cut(st.SurfaceBg.Render("x"), "x")
	if !ok || set == "" || s == "" {
		return s
	}
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[m")
	return set + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+set) + "\x1b[m"
}

// hangRe is what continuation lines of a wrapped row are indented by: its indentation, cursor
// and check or radio mark.
var hangRe = regexp.MustCompile(`^\s*(?:(?:➜|›|-) )?\s*(?:[(\[].[)\]] )?`)

// WrapLine wraps one styled row to w columns; the rows after the first hang under its text.
func WrapLine(s string, w int) []string {
	if w < 1 || lipgloss.Width(s) <= w {
		return []string{s}
	}
	hang := lipgloss.Width(hangRe.FindString(ansi.Strip(s)))
	if hang > w/2 {
		hang = 0
	}
	// A hyphen is a place to break for the wrapper: not in a flag of a command on screen.
	const hold = "\u2011"
	rows := strings.Split(lipgloss.Wrap(strings.ReplaceAll(ansi.TruncateLeft(s, hang, ""), "-", hold), w-hang, " "), "\n")
	rows[0] = ansi.Truncate(s, hang, "") + rows[0]
	for i := 1; i < len(rows); i++ {
		rows[i] = strings.Repeat(" ", hang) + strings.TrimLeft(rows[i], " ")
	}
	for i := range rows {
		rows[i] = strings.ReplaceAll(rows[i], hold, "-")
	}
	return rows
}

func gradientSteps(stops [3]string, n int) []string {
	if n <= 1 {
		return []string{stops[0]}
	}
	c0 := parseHex(stops[0])
	c1 := parseHex(stops[1])
	c2 := parseHex(stops[2])
	out := make([]string, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		var rgb [3]int
		if t <= 0.5 {
			rgb = lerpRGB(c0, c1, t*2)
		} else {
			rgb = lerpRGB(c1, c2, (t-0.5)*2)
		}
		out[i] = fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2])
	}
	return out
}

func parseHex(h string) [3]int {
	h = strings.TrimPrefix(strings.TrimSpace(h), "#")
	if len(h) != 6 {
		return [3]int{143, 115, 255}
	}
	r, _ := strconv.ParseInt(h[0:2], 16, 32)
	g, _ := strconv.ParseInt(h[2:4], 16, 32)
	b, _ := strconv.ParseInt(h[4:6], 16, 32)
	return [3]int{int(r), int(g), int(b)}
}

func lerpRGB(a, b [3]int, t float64) [3]int {
	clamp := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return v
	}
	return [3]int{
		clamp(int(math.Round(float64(a[0]) + float64(b[0]-a[0])*t))),
		clamp(int(math.Round(float64(a[1]) + float64(b[1]-a[1])*t))),
		clamp(int(math.Round(float64(a[2]) + float64(b[2]-a[2])*t))),
	}
}
