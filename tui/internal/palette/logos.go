// Package palette — authentic fastfetch built-in ASCII logos (Windows 11, Arch Linux,
// Ubuntu, Linux Tux) rendered with Umbra design-token colors, plus the full-size Umbra
// Eclipse + ANSI Shadow block-letter ASCII logo.
package palette

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// UmbraWordmark is Umbra's full-size Eclipse + ANSI Shadow block-letter ASCII logo
// (17 lines tall, matching the visual scale of fastfetch built-in logos).
var UmbraWordmark = []string{
	"             ▄▄██████████▄▄             ",
	"          ▄████▀▀▀▀▀▀▀▀▀▀████▄          ",
	"        ▄███▀    ▄▄▄▄▄▄    ▀███▄        ",
	"       ███▀    ▄████████▄    ▀███       ",
	"      ███     ████████████     ███      ",
	"      ███     ████████████     ███      ",
	"       ███▄    ▀████████▀    ▄███       ",
	"        ▀███▄    ▀▀▀▀▀▀    ▄███▀        ",
	"          ▀████▄▄▄▄▄▄▄▄▄▄████▀          ",
	"             ▀▀██████████▀▀             ",
	"",
	"██╗   ██╗███╗   ███╗██████╗ ██████╗  █████╗ ",
	"██║   ██║████╗ ████║██╔══██╗██╔══██╗██╔══██╗",
	"██║   ██║██╔████╔██║██████╔╝██████╔╝███████║",
	"██║   ██║██║╚██╔╝██║██╔══██╗██╔══██╗██╔══██║",
	"╚██████╔╝██║ ╚═╝ ██║██████╔╝██║  ██║██║  ██║",
	" ╚═════╝ ╚═╝     ╚═╝╚═════╝ ╚═╝  ╚═╝╚═╝  ╚═╝",
}

// Verbatim fastfetch built-in ASCII logos (src/logo/ascii/{a/arch,u/ubuntu,w/windows_11,l/linux}.txt).
const (
	ffArch = `                  -` + "`" + `
                 .o+` + "`" + `
                ` + "`" + `ooo/
               ` + "`" + `+oooo:
              ` + "`" + `+oooooo:
              -+oooooo+:
            ` + "`" + `/:-:++oooo+:
           ` + "`" + `/++++/+++++++:
          ` + "`" + `/++++++++++++++:
         ` + "`" + `/+++o$2oooooooo$1oooo/
        ./$2ooosssso++osssssso$1+` + "`" + `
$2       .oossssso-` + "````" + `/ossssss+` + "`" + `
      -osssssso.      :ssssssso.
     :osssssss/        osssso+++.
    /ossssssss/        +ssssooo/-
  ` + "`" + `/ossssso+/:-        -:/+osssso+-
 ` + "`" + `+sso+:-` + "`" + `                 ` + "`" + `.-/+oso:
` + "`" + `++:.                           ` + "`" + `-/+/
.` + "`" + `                                 ` + "`" + `/`

	ffUbuntu = `                             ....
              $2.',:clooo:  $1.:looooo:.
           $2.;looooooooc  $1.oooooooooo'
        $2.;looooool:,''.  $1:ooooooooooc
       $2;looool;.         $1'oooooooooo,
      $2;clool'             $1.cooooooc.  $2,,
         $2...                $1......  $2.:oo,
  $1.;clol:,.                        $2.loooo'
 $1:ooooooooo,                        $2'ooool
$1'ooooooooooo.                        $2loooo.
$1'ooooooooool                         $2coooo.
 $1,loooooooc.                        $2.loooo.
   $1.,;;;'.                          $2;ooooc
       $2...                         $2,ooool.
    $2.cooooc.              $1..',,'.  $2.cooo.
      $2;ooooo:.           $1;oooooooc.  $2:l.
       $2.coooooc,..      $1coooooooooo.
         $2.:ooooooolc:. $1.ooooooooooo'
           $2.':loooooo;  $1,oooooooooc
               $2..';::c'  $1.;loooo:'`

	ffWindows11 = `$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////
$1/////////////////  $2/////////////////

$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////
$3/////////////////  $4/////////////////`

	ffLinux = `        $2#####
       $2#######
       $2##$1O$2#$1O$2##
       $2#$3#####$2#
     $2##$1##$3###$1##$2##
    $2#$1##########$2##
   $2#$1############$2##
   $2#$1############$2###
  $3##$2#$1###########$2##$3#
$3######$2#$1#######$2#$3######
$3#######$2#$1#####$2#$3#######
  $3#####$2#######$3#####`
)

// FastfetchLogo returns the authentic fastfetch built-in ASCII logo for the selected
// OS/distro target, colored using the active Umbra theme's palette roles.
func (st Styles) FastfetchLogo(targetKind, distro string) []string {
	d := strings.ToLower(strings.TrimSpace(distro))
	switch {
	case targetKind == "powershell" || strings.Contains(d, "win"):
		return st.renderFastfetchTemplate(ffWindows11, [4]string{st.Info, st.Link, st.Accent, st.Accent2})
	case strings.Contains(d, "arch"):
		return st.renderFastfetchTemplate(ffArch, [4]string{st.Info, st.Accent, st.Link, st.Accent2})
	case strings.Contains(d, "ubuntu"):
		return st.renderFastfetchTemplate(ffUbuntu, [4]string{st.Accent2, st.WarnHex, st.ErrCol, st.Accent})
	default:
		return st.renderFastfetchTemplate(ffLinux, [4]string{st.Fg, st.Accent, st.WarnHex, st.Info})
	}
}

// renderFastfetchTemplate parses fastfetch's $1..$4 color directives across lines
// and renders every segment on st.Surface so panel backgrounds stay seamless.
func (st Styles) renderFastfetchTemplate(tmpl string, slots [4]string) []string {
	surfC := lipgloss.Color(st.Surface)
	curHex := slots[0]
	rawLines := strings.Split(tmpl, "\n")
	out := make([]string, 0, len(rawLines))

	for _, line := range rawLines {
		var b strings.Builder
		b.WriteString(lipgloss.NewStyle().Background(surfC).Render("  "))
		var chunk strings.Builder
		flush := func() {
			if chunk.Len() > 0 {
				b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(curHex)).Background(surfC).Render(chunk.String()))
				chunk.Reset()
			}
		}
		for i := 0; i < len(line); i++ {
			if line[i] == '$' && i+1 < len(line) && line[i+1] >= '1' && line[i+1] <= '4' {
				flush()
				curHex = slots[line[i+1]-'1']
				i++
				continue
			}
			chunk.WriteByte(line[i])
		}
		flush()
		out = append(out, b.String())
	}
	return out
}

// SplashBanner returns the Umbra Eclipse + full-size ASCII wordmark styled on st.Bg
// (used on startup/relaunch splash screens).
func (st Styles) SplashBanner(shineFrame int) []string {
	return st.renderWordmark(st.Bg, shineFrame)
}

// PreviewWordmark returns the Umbra Eclipse + full-size ASCII wordmark styled on st.Surface
// (used inside the right-hand LIVE PREVIEW panel).
func (st Styles) PreviewWordmark(shineFrame int) []string {
	return st.renderWordmark(st.Surface, shineFrame)
}

func (st Styles) renderWordmark(bgHex string, shineFrame int) []string {
	bgC := lipgloss.Color(bgHex)
	wordmarkStart := len(UmbraWordmark) - 6
	cols := gradientSteps(st.CoronaHex, max(1, wordmarkStart))
	wCols := gradientSteps(st.CoronaHex, 6)
	out := make([]string, 0, len(UmbraWordmark))
	for i, l := range UmbraWordmark {
		if i >= wordmarkStart {
			if bgHex == st.Bg && shineFrame >= 1 && shineFrame <= ShineFrames {
				out = append(out, st.Sweep(l, shineFrame))
			} else {
				out = append(out, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(wCols[i-wordmarkStart])).Background(bgC).Render(l))
			}
		} else {
			out = append(out, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(cols[i])).Background(bgC).Render(l))
		}
	}
	return out
}
