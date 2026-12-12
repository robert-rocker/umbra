// Package palette provides Lip Gloss v2 styles, edge-to-edge full-canvas painting,
// animated flowing Corona gradient borders, wordmark light-sweep, and progress bars
// for Umbra's three color variants (umbra, void, lux), matching brand/tokens/umbra.json
// (ADR 0025, ADR 0050).
package palette

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// ShineFrames is the number of frames in one corona light-sweep across the wordmark.
const ShineFrames = 20

const shineHalf = 2

// Styles holds the resolved Lip Gloss styles and raw hex tokens for one theme variant.
type Styles struct {
	Variant    umbra.ThemeVariant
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

// For builds Lip Gloss v2 styles for the requested Umbra theme variant.
func For(v umbra.ThemeVariant) Styles {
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

	bgC := lipgloss.Color(bg)
	surfC := lipgloss.Color(surface)
	borderC := lipgloss.Color(border)
	fgC := lipgloss.Color(fg)
	mutedC := lipgloss.Color(fgMuted)
	accentC := lipgloss.Color(accent)
	accent2C := lipgloss.Color(accent2)

	return Styles{
		Variant:    v,
		Bg:         bg,
		Surface:    surface,
		Border:     border,
		Fg:         fg,
		FgMuted:    fgMuted,
		Accent:     accent,
		Accent2:    accent2,
		Info:       info,
		WarnHex:    warn,
		OKCol:      okCol,
		ErrCol:     errCol,
		Link:       link,
		CoronaHex:  corona,
		Canvas:     lipgloss.NewStyle().Background(bgC).Foreground(fgC),
		SurfaceBg:  lipgloss.NewStyle().Background(surfC).Foreground(fgC),
		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderC).
			Background(surfC).
			Foreground(fgC).
			Padding(0, 1),
		Title:      lipgloss.NewStyle().Bold(true).Foreground(accentC).Background(surfC),
		Subtitle:   lipgloss.NewStyle().Foreground(mutedC).Background(bgC),
		Selected:   lipgloss.NewStyle().Bold(true).Foreground(accent2C).Background(borderC),
		SelectedBg: lipgloss.NewStyle().Foreground(fgC).Background(borderC),
		Normal:     lipgloss.NewStyle().Foreground(fgC).Background(surfC),
		Muted:      lipgloss.NewStyle().Foreground(mutedC).Background(surfC),
		InfoStyle:  lipgloss.NewStyle().Foreground(lipgloss.Color(info)).Background(surfC),
		OK:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(okCol)).Background(surfC),
		Warn:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(warn)).Background(surfC),
		Error:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(errCol)).Background(surfC),
		LinkStyle:  lipgloss.NewStyle().Foreground(lipgloss.Color(link)).Background(surfC),
		StepOn:     lipgloss.NewStyle().Bold(true).Foreground(accent2C).Background(bgC),
		StepDone:   lipgloss.NewStyle().Foreground(lipgloss.Color(okCol)).Background(bgC),
		StepOff:    lipgloss.NewStyle().Foreground(mutedC).Background(bgC),
		Rule:       lipgloss.NewStyle().Foreground(borderC).Background(bgC),
		FooterKey:  lipgloss.NewStyle().Bold(true).Foreground(accentC).Background(bgC),
		FooterDesc: lipgloss.NewStyle().Foreground(mutedC).Background(bgC),
		Badge:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(info)).Background(borderC).Padding(0, 1),
	}
}

// Panel draws a flush, zero-padding box of exact dimensions (w x h) with the title embedded
// directly into the top border. When focused is true, the heavy border (┏━┓┃┗━┛) renders an
// animated flowing Corona gradient driven by animFrame; unfocused panels use a crisp light border.
func (st Styles) Panel(title string, lines []string, w, h int, focused bool, animFrame int) string {
	if w < 10 {
		w = 10
	}
	if h < 4 {
		h = 4
	}
	innerW := w - 2
	innerH := h - 2

	tl, tr, bl, br, hz, vt := "┌", "┐", "└", "┘", "─", "│"
	if focused {
		tl, tr, bl, br, hz, vt = "┏", "┓", "┗", "┛", "━", "┃"
	}

	bgC := lipgloss.Color(st.Bg)
	surfC := lipgloss.Color(st.Surface)
	borderColor := lipgloss.Color(st.Border)

	paintBorder := func(x, y int, ch string) string {
		if !focused {
			return lipgloss.NewStyle().Foreground(borderColor).Background(bgC).Render(ch)
		}
		col := st.animatedBorderColor(x, y, w, h, animFrame)
		return lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Background(bgC).Render(ch)
	}

	rows := make([]string, 0, h)

	// Top border with inline title: ┏━ TITLE ━━━━━━━━━┓
	var top strings.Builder
	top.WriteString(paintBorder(0, 0, tl))
	titleText := ""
	if strings.TrimSpace(title) != "" {
		titleText = " " + strings.TrimSpace(title) + " "
		if len([]rune(titleText)) > innerW-2 {
			r := []rune(titleText)
			titleText = string(r[:max(0, innerW-3)]) + "… "
		}
	}
	titleRunes := []rune(titleText)
	titleStyle := lipgloss.NewStyle().Bold(focused).Foreground(lipgloss.Color(st.FgMuted)).Background(bgC)
	if focused {
		titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.Accent)).Background(bgC)
	}
	x := 1
	if len(titleRunes) > 0 && innerW >= 4 {
		top.WriteString(paintBorder(x, 0, hz))
		x++
		top.WriteString(titleStyle.Render(titleText))
		x += lipgloss.Width(titleText)
	}
	for ; x <= innerW; x++ {
		top.WriteString(paintBorder(x, 0, hz))
	}
	top.WriteString(paintBorder(w-1, 0, tr))
	rows = append(rows, top.String())

	// Body rows (exact innerH rows, exact innerW width on st.Surface, zero wasted padding).
	padRow := lipgloss.NewStyle().Background(surfC).Foreground(lipgloss.Color(st.Fg))
	for rowIdx := 0; rowIdx < innerH; rowIdx++ {
		content := ""
		if rowIdx < len(lines) {
			content = lines[rowIdx]
		}
		visW := lipgloss.Width(content)
		if visW < innerW {
			content += padRow.Render(strings.Repeat(" ", innerW-visW))
		} else if visW > innerW {
			content = truncateVisible(content, innerW)
		}
		y := rowIdx + 1
		rows = append(rows, paintBorder(0, y, vt)+content+paintBorder(w-1, y, vt))
	}

	// Bottom border: ┗━━━━━━━━━━━━━┛
	var bot strings.Builder
	bot.WriteString(paintBorder(0, h-1, bl))
	for x := 1; x <= innerW; x++ {
		bot.WriteString(paintBorder(x, h-1, hz))
	}
	bot.WriteString(paintBorder(w-1, h-1, br))
	rows = append(rows, bot.String())

	return strings.Join(rows, "\n")
}

// animatedBorderColor computes a smoothly flowing 3-stop Corona gradient along the perimeter.
func (st Styles) animatedBorderColor(x, y, w, h, frame int) string {
	nx := float64(x) / float64(max(1, w-1))
	ny := float64(y) / float64(max(1, h-1))
	phase := float64(frame%60) / 60.0
	t := math.Mod(nx*0.65+ny*0.35+phase, 1.0)
	if t > 0.5 {
		t = (1.0 - t) * 2.0
	} else {
		t = t * 2.0
	}
	c0 := parseHex(st.CoronaHex[0])
	c1 := parseHex(st.CoronaHex[1])
	c2 := parseHex(st.CoronaHex[2])
	var rgb [3]int
	if t <= 0.5 {
		rgb = lerpRGB(c0, c1, t*2)
	} else {
		rgb = lerpRGB(c1, c2, (t-0.5)*2)
	}
	return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2])
}

// Sweep renders s with a corona light-sweep at frame (1..ShineFrames) moving left to right
// over the header canvas background. Frame <= 0 or > ShineFrames renders still bold text.
func (st Styles) Sweep(s string, frame int) string {
	base := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.Fg)).Background(lipgloss.Color(st.Bg))
	if frame < 1 || frame > ShineFrames {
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
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c)).Background(lipgloss.Color(st.Bg)).Render(string(r)))
	}
	return b.String()
}

// ProgressBar renders a corona-gradient progress bar on the panel surface.
// When total > 0 it renders determinate fill (done/total); when total <= 0 it
// renders an animated indeterminate corona pulse wave using pulseFrame.
func (st Styles) ProgressBar(done, total, width, pulseFrame int) string {
	if width < 8 {
		width = 8
	}
	surfC := lipgloss.Color(st.Surface)
	trackStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(st.Border)).Background(surfC)
	cols := gradientSteps(st.CoronaHex, width)

	var b strings.Builder
	if total > 0 {
		if done < 0 {
			done = 0
		}
		if done > total {
			done = total
		}
		fill := width * done / total
		for i := 0; i < width; i++ {
			if i < fill {
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(cols[i])).Background(surfC).Render("█"))
			} else {
				b.WriteString(trackStyle.Render("░"))
			}
		}
		return b.String()
	}

	segW := max(4, width/4)
	head := pulseFrame % (width + segW)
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
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Background(lipgloss.Color(st.Surface)).Render("██")
}

func truncateVisible(s string, maxW int) string {
	if lipgloss.Width(s) <= maxW {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(maxW).Render(s)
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
	return [3]int{
		a[0] + int(float64(b[0]-a[0])*t),
		a[1] + int(float64(b[1]-a[1])*t),
		a[2] + int(float64(b[2]-a[2])*t),
	}
}
