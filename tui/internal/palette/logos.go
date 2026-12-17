// Package palette — authentic fastfetch built-in ASCII logos (Windows 11, Arch Linux,
// Ubuntu, Fedora, Linux Tux) in both full (100/120-col) and small (80-col compact) sizes,
// plus the full-size Umbra Eclipse + ANSI Shadow block-letter ASCII logo.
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

// Verbatim fastfetch built-in ASCII logos (MIT license): full size and small size.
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

	ffArchSmall = `      /\
     /  \
    /\   \
   /      \
  /   ,,   \
 /   |  |  -\
/_-''    ''-_\`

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

	ffUbuntuSmall = `         _
     ---(_)
 _/  ---  \
(_) |   |
  \  --- _/
     ---(_)`

	ffFedora = `             .',;::::;,'.
         .';:cccccccccccc:;,.
      .;cccccccccccccccccccccc;.
    .:cccccccccccccccccccccccccc:.
  .;ccccccccccccc;.:dddl:.;ccccccc;.
 .:ccccccccccccc;OWMKOOXMWd;ccccccc:.
.:ccccccccccccc;KMMc;cc;xMMc:ccccccc:.
,cccccccccccccc;MMM.;cc;;WW::cccccccc,
:cccccccccccccc;MMM.;cccccccccccccccc:
:ccccccc;oxOOOo;MMM0OOk.;cccccccccccc:
cccccc:0MMKxdd:;MMMkddc.;cccccccccccc;
ccccc:XM0';cccc;MMM.;cccccccccccccccc'
ccccc;MMo;ccccc;MMW.;ccccccccccccccc;
ccccc;0MNc.ccc.xMMd:ccccccccccccccc;
cccccc;dNMWXXXWM0::cccccccccccccc:,
cccccccc;.:odl:.;cccccccccccccc:,.
:cccccccccccccccccccccccccccc:'.
.:cccccccccccccccccccccc:;,..
  '::cccccccccccccc::;,.`

	ffFedoraSmall = `        ,'''''.
       |   ,.  |
       |  |  '_'
  ,....|  |..
.'  ,_;   ..'
|  |   |  |
|  ',_,'  |
 '.     ,'
   '''''`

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

	ffWindowsSmall = `////////  ////////
////////  ////////
////////  ////////

////////  ////////
////////  ////////
////////  ////////`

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

// DistroLogoLines returns the plain-text fastfetch logo lines for family, picking the compact
// logo at 80 columns and the full logo at 100/120 columns.
func DistroLogoLines(family string, compact bool) []string {
	raw := ""
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "arch":
		if compact {
			raw = ffArchSmall
		} else {
			raw = stripSlots(ffArch)
		}
	case "ubuntu":
		if compact {
			raw = ffUbuntuSmall
		} else {
			raw = stripSlots(ffUbuntu)
		}
	case "fedora":
		if compact {
			raw = ffFedoraSmall
		} else {
			raw = stripSlots(ffFedora)
		}
	case "powershell", "windows":
		if compact {
			raw = ffWindowsSmall
		} else {
			raw = stripSlots(ffWindows11)
		}
	default:
		raw = stripSlots(ffLinux)
	}
	return strings.Split(strings.TrimRight(raw, "\n"), "\n")
}

func stripSlots(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '$' && i+1 < len(s) && s[i+1] >= '1' && s[i+1] <= '4' {
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// scaleLines2x doubles each character horizontally and each line vertically to render a
// sharp, aspect-ratio-preserving 2x logo on fullscreen terminals (e.g. 200+ x 48+).
func scaleLines2x(lines []string) []string {
	out := make([]string, 0, len(lines)*2)
	for _, l := range lines {
		var b strings.Builder
		for _, r := range l {
			b.WriteRune(r)
			b.WriteRune(r)
		}
		doubled := b.String()
		out = append(out, doubled, doubled)
	}
	return out
}

// ResponsiveDistroLogoLines picks the best-fitting fastfetch logo tier for a panel of
// innerW x innerH:
//   - 1/4 screen (narrow or short): compact small fastfetch logo
//   - 1/2 screen (horizontal or vertical): full fastfetch logo
//   - Fullscreen (innerW >= 80 && innerH >= 42): 2x scaled crisp fastfetch logo
func ResponsiveDistroLogoLines(family string, innerW, innerH int) []string {
	full := DistroLogoLines(family, false)
	maxW := 0
	for _, l := range full {
		if n := len([]rune(l)); n > maxW {
			maxW = n
		}
	}
	// Fullscreen tier: 2x scale when doubled logo fits comfortably with margins.
	if innerW >= maxW*2+4 && innerH >= len(full)*2+2 {
		return scaleLines2x(full)
	}
	// Standard / 1/2-screen tier: full fastfetch logo when it fits inside the panel.
	if innerW >= maxW+2 && innerH >= len(full) {
		return full
	}
	// 1/4-screen / compact tier: small fastfetch logo.
	return DistroLogoLines(family, true)
}

// DistroLogo renders the family's fastfetch logo centered in width innerW on st.Surface.
func (st Styles) DistroLogo(family string, compact bool, innerW int) []string {
	lines := DistroLogoLines(family, compact)
	return st.renderBrandLogoLines(family, lines, innerW)
}

// ResponsiveDistroLogo renders the best-fitting logo tier (compact, full, or 2x fullscreen)
// centered both horizontally (within innerW) and vertically (within innerH minus footerRows).
func (st Styles) ResponsiveDistroLogo(family string, innerW, innerH, footerRows int) []string {
	lines := ResponsiveDistroLogoLines(family, innerW, max(8, innerH-footerRows))
	return st.renderBrandLogoLines(family, lines, innerW)
}

func (st Styles) renderBrandLogoLines(family string, lines []string, innerW int) []string {
	maxW := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > maxW {
			maxW = n
		}
	}
	brand := BrandColor(family)
	fgStyle := st.Style(brand, "surface", true)
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		padL := max(0, (innerW-maxW)/2)
		out = append(out, st.SurfaceBg.Render(strings.Repeat(" ", padL))+fgStyle.Render(l))
	}
	return out
}

// FastfetchLogo returns the authentic fastfetch built-in ASCII logo for the selected
// OS/distro target, colored using the active Umbra theme's palette roles.
func (st Styles) FastfetchLogo(targetKind, distro string) []string {
	d := strings.ToLower(strings.TrimSpace(distro))
	switch {
	case targetKind == "powershell" || strings.Contains(d, "win"):
		return st.renderFastfetchTemplate(ffWindows11, [4]string{st.Info, st.Link, st.Accent, st.Accent2})
	case strings.Contains(d, "arch"):
		return st.renderFastfetchTemplate(ffArch, [4]string{st.Info, st.Accent, st.Link, st.Accent2})
	case strings.Contains(d, "fedora"):
		return st.renderFastfetchTemplate(ffFedora, [4]string{st.Link, st.Info, st.Accent, st.Accent2})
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
		b.WriteString(st.SurfaceBg.Render("  "))
		var chunk strings.Builder
		flush := func() {
			if chunk.Len() > 0 {
				if st.Profile == ProfileNone {
					b.WriteString(chunk.String())
				} else {
					b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(curHex)).Background(surfC).Render(chunk.String()))
				}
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

// SplashBanner returns the Umbra Eclipse + full-size ASCII wordmark styled on st.Bg.
func (st Styles) SplashBanner(shineFrame int) []string {
	return st.renderWordmark("bg", shineFrame)
}

// PreviewWordmark returns the Umbra Eclipse + full-size ASCII wordmark styled on st.Surface.
func (st Styles) PreviewWordmark(shineFrame int) []string {
	return st.renderWordmark("surface", shineFrame)
}

// ResponsiveWordmark renders the Umbra Eclipse + ASCII wordmark scaled to fit innerW x innerH:
//   - Fullscreen (innerW >= 84 && innerH >= 38): 2x Eclipse + crisp bold wordmark
//   - Standard (innerW >= 44 && innerH >= 20): full 17-line Eclipse + wordmark
//   - Compact (1/4 screen): 6-line UMBRA wordmark only
func (st Styles) ResponsiveWordmark(bgRole string, innerW, innerH, shineFrame int) []string {
	if innerW < 44 || innerH < 17 {
		return st.renderWordmarkSubset(bgRole, UmbraWordmark[len(UmbraWordmark)-6:], 0, shineFrame)
	}
	if innerW >= 84 && innerH >= 36 {
		eclipse := scaleLines2x(UmbraWordmark[:10])
		word := UmbraWordmark[len(UmbraWordmark)-6:]
		combined := make([]string, 0, len(eclipse)+1+len(word))
		combined = append(combined, eclipse...)
		combined = append(combined, "")
		combined = append(combined, word...)
		return st.renderWordmarkSubset(bgRole, combined, len(eclipse)+1, shineFrame)
	}
	return st.renderWordmark(bgRole, shineFrame)
}

func (st Styles) renderWordmark(bgRole string, shineFrame int) []string {
	return st.renderWordmarkSubset(bgRole, UmbraWordmark, len(UmbraWordmark)-6, shineFrame)
}

func (st Styles) renderWordmarkSubset(bgRole string, lines []string, wordmarkStart, shineFrame int) []string {
	bgHex := st.RoleColor(bgRole)
	bgC := lipgloss.Color(bgHex)
	eCols := gradientSteps(st.CoronaHex, max(1, wordmarkStart))
	wCount := max(1, len(lines)-wordmarkStart)
	wCols := gradientSteps(st.CoronaHex, wCount)
	out := make([]string, 0, len(lines))
	for i, l := range lines {
		if st.Profile == ProfileNone {
			out = append(out, lipgloss.NewStyle().Bold(true).Render(l))
			continue
		}
		if i >= wordmarkStart {
			if bgRole == "bg" && shineFrame >= 1 && shineFrame <= ShineFrames {
				out = append(out, st.SweepOn(l, shineFrame, bgRole))
			} else {
				idx := min(len(wCols)-1, i-wordmarkStart)
				out = append(out, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(wCols[idx])).Background(bgC).Render(l))
			}
		} else {
			idx := min(len(eCols)-1, i)
			out = append(out, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(eCols[idx])).Background(bgC).Render(l))
		}
	}
	return out
}
