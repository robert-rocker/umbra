package tokens

import (
	"fmt"
	"strings"
)

// RenderWindowsTerminal renders Windows Terminal JSON scheme with exact key ordering.
func RenderWindowsTerminal(v Variant) string {
	c := v.C
	name := v.Label
	if v.Key == "umbra" {
		name = "Umbra"
	}
	type wtScheme struct {
		Name                string `json:"name"`
		Background          string `json:"background"`
		Foreground          string `json:"foreground"`
		CursorColor         string `json:"cursorColor"`
		SelectionBackground string `json:"selectionBackground"`
		Black               string `json:"black"`
		Red                 string `json:"red"`
		Green               string `json:"green"`
		Yellow              string `json:"yellow"`
		Blue                string `json:"blue"`
		Purple              string `json:"purple"`
		Cyan                string `json:"cyan"`
		White               string `json:"white"`
		BrightBlack         string `json:"brightBlack"`
		BrightRed           string `json:"brightRed"`
		BrightGreen         string `json:"brightGreen"`
		BrightYellow        string `json:"brightYellow"`
		BrightBlue          string `json:"brightBlue"`
		BrightPurple        string `json:"brightPurple"`
		BrightCyan          string `json:"brightCyan"`
		BrightWhite         string `json:"brightWhite"`
	}
	s := wtScheme{
		Name:                name,
		Background:          c["umbra"],
		Foreground:          c["starlight"],
		CursorColor:         v.Cursor,
		SelectionBackground: v.Sel,
		Black:               v.ANSI["black"],
		Red:                 v.ANSI["red"],
		Green:               v.ANSI["green"],
		Yellow:              v.ANSI["yellow"],
		Blue:                v.ANSI["blue"],
		Purple:              v.ANSI["magenta"],
		Cyan:                v.ANSI["cyan"],
		White:               v.ANSI["white"],
		BrightBlack:         v.Bright["black"],
		BrightRed:           v.Bright["red"],
		BrightGreen:         v.Bright["green"],
		BrightYellow:        v.Bright["yellow"],
		BrightBlue:          v.Bright["blue"],
		BrightPurple:        v.Bright["magenta"],
		BrightCyan:          v.Bright["cyan"],
		BrightWhite:         v.Bright["white"],
	}
	return marshalIndentedJSON(s)
}

// RenderGhostty renders a Ghostty theme file.
func RenderGhostty(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{"# " + tm.Header}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("palette = %d=%s", i, v.ANSI[n]))
	}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("palette = %d=%s", i+8, v.Bright[n]))
	}
	lines = append(lines,
		"background = "+c["umbra"],
		"foreground = "+c["starlight"],
		"cursor-color = "+v.Cursor,
		"selection-background = "+v.Sel,
		"selection-foreground = "+c["starlight"],
	)
	return strings.Join(lines, "\n") + "\n"
}

// RenderAlacritty renders an Alacritty TOML theme.
func RenderAlacritty(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{
		"# " + tm.Header, "",
		"[colors.primary]",
		fmt.Sprintf("background = %q", c["umbra"]),
		fmt.Sprintf("foreground = %q", c["starlight"]), "",
		"[colors.cursor]",
		fmt.Sprintf("text = %q", c["umbra"]),
		fmt.Sprintf("cursor = %q", v.Cursor), "",
		"[colors.selection]",
		fmt.Sprintf("text = %q", c["starlight"]),
		fmt.Sprintf("background = %q", v.Sel), "",
	}
	for _, grp := range []struct {
		name string
		pal  map[string]string
	}{
		{"normal", v.ANSI},
		{"bright", v.Bright},
	} {
		lines = append(lines, "[colors."+grp.name+"]")
		for _, n := range tm.ANSIOrder {
			lines = append(lines, fmt.Sprintf("%s = %q", n, grp.pal[n]))
		}
		lines = append(lines, "")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// RenderKitty renders a Kitty .conf theme.
func RenderKitty(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{
		"# " + tm.Header,
		"foreground " + c["starlight"],
		"background " + c["umbra"],
		"selection_foreground " + c["starlight"],
		"selection_background " + v.Sel,
		"cursor " + v.Cursor,
		"active_border_color " + c["ultraviolet"],
		"inactive_border_color " + c["dusk"],
		"active_tab_foreground " + c["umbra"],
		"active_tab_background " + c["ultraviolet"],
		"inactive_tab_foreground " + c["ash"],
		"inactive_tab_background " + c["penumbra"],
	}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("color%d %s", i, v.ANSI[n]))
	}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("color%d %s", i+8, v.Bright[n]))
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderTmux renders a tmux style file.
func RenderTmux(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{
		"# " + tm.Header,
		fmt.Sprintf(`set -g status-style "bg=%s,fg=%s"`, c["penumbra"], c["starlight"]),
		fmt.Sprintf(`set -g window-status-style "bg=%s,fg=%s"`, c["penumbra"], c["ash"]),
		fmt.Sprintf(`set -g window-status-current-style "bg=%s,fg=%s,bold"`, c["ultraviolet"], c["umbra"]),
		fmt.Sprintf(`set -g pane-border-style "fg=%s"`, c["dusk"]),
		fmt.Sprintf(`set -g pane-active-border-style "fg=%s"`, c["ultraviolet"]),
		fmt.Sprintf(`set -g message-style "bg=%s,fg=%s"`, c["penumbra"], c["plasma"]),
		fmt.Sprintf(`set -g mode-style "bg=%s,fg=%s"`, v.Sel, c["starlight"]),
		fmt.Sprintf(`set -g display-panes-active-colour "%s"`, c["plasma"]),
		fmt.Sprintf(`set -g display-panes-colour "%s"`, c["ash"]),
		fmt.Sprintf(`set -g clock-mode-colour "%s"`, c["ultraviolet"]),
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderZellij renders a Zellij KDL theme.
func RenderZellij(tm *TokenMap, v Variant) string {
	c := v.C
	comp := func(name, base, bg, e0, e1, e2, e3 string) string {
		return fmt.Sprintf(
			"        %s {\n            base %s\n            background %s\n            emphasis_0 %s\n            emphasis_1 %s\n            emphasis_2 %s\n            emphasis_3 %s\n        }\n",
			name, RGB(base), RGB(bg), RGB(e0), RGB(e1), RGB(e2), RGB(e3),
		)
	}
	fg, bg, sf := c["starlight"], c["umbra"], c["penumbra"]
	uv, pl, io, co := c["ultraviolet"], c["plasma"], c["ion"], c["corona"]

	var b strings.Builder
	b.WriteString(comp("text_unselected", fg, bg, co, io, c["ok"], pl))
	b.WriteString(comp("text_selected", fg, v.Sel, co, io, c["ok"], pl))
	b.WriteString(comp("ribbon_unselected", c["ash"], sf, c["error"], fg, io, pl))
	b.WriteString(comp("ribbon_selected", bg, uv, c["error"], co, io, pl))
	b.WriteString(comp("table_title", uv, bg, co, io, c["ok"], pl))
	b.WriteString(comp("table_cell_unselected", fg, bg, co, io, c["ok"], pl))
	b.WriteString(comp("table_cell_selected", fg, v.Sel, co, io, c["ok"], pl))
	b.WriteString(comp("list_unselected", fg, bg, co, io, c["ok"], pl))
	b.WriteString(comp("list_selected", fg, v.Sel, co, io, c["ok"], pl))
	b.WriteString(comp("frame_unselected", c["dusk"], bg, co, io, c["ok"], pl))
	b.WriteString(comp("frame_selected", uv, bg, co, io, c["ok"], pl))
	b.WriteString(comp("frame_highlight", pl, bg, co, io, c["ok"], uv))
	b.WriteString(comp("exit_code_success", c["ok"], bg, co, io, c["ok"], pl))
	b.WriteString(comp("exit_code_error", c["error"], bg, co, io, c["ok"], pl))

	players := []string{
		uv, pl, io, co, c["ok"], c["error"], c["link"],
		v.Bright["magenta"], v.Bright["cyan"], v.Bright["blue"],
	}
	b.WriteString("        multiplayer_user_colors {\n")
	for i, p := range players {
		fmt.Fprintf(&b, "            player_%d %s\n", i+1, RGB(p))
	}
	b.WriteString("        }\n")

	return fmt.Sprintf("// %s\nthemes {\n    %s {\n%s    }\n}\n", tm.Header, v.Name, b.String())
}

// RenderBtop renders a btop .theme file.
func RenderBtop(tm *TokenMap, v Variant) string {
	c := v.C
	type kv struct{ k, val string }
	keys := []kv{
		{"main_bg", c["umbra"]}, {"main_fg", c["starlight"]}, {"title", c["starlight"]}, {"hi_fg", c["plasma"]},
		{"selected_bg", v.Sel}, {"selected_fg", c["starlight"]}, {"inactive_fg", c["ash"]},
		{"graph_text", c["ash"]}, {"meter_bg", c["dusk"]}, {"proc_misc", c["ion"]},
		{"cpu_box", c["ultraviolet"]}, {"mem_box", c["ok"]}, {"net_box", c["plasma"]}, {"proc_box", c["ion"]},
		{"div_line", c["dusk"]},
		{"temp_start", c["ok"]}, {"temp_mid", c["corona"]}, {"temp_end", c["error"]},
		{"cpu_start", c["ultraviolet"]}, {"cpu_mid", c["plasma"]}, {"cpu_end", c["corona"]},
		{"free_start", c["ok"]}, {"free_mid", c["ok"]}, {"free_end", c["ion"]},
		{"cached_start", c["link"]}, {"cached_mid", c["link"]}, {"cached_end", c["ion"]},
		{"available_start", c["ion"]}, {"available_mid", c["ion"]}, {"available_end", c["ok"]},
		{"used_start", c["corona"]}, {"used_mid", c["plasma"]}, {"used_end", c["error"]},
		{"download_start", c["ion"]}, {"download_mid", c["link"]}, {"download_end", c["ultraviolet"]},
		{"upload_start", c["plasma"]}, {"upload_mid", c["corona"]}, {"upload_end", c["error"]},
		{"process_start", c["ultraviolet"]}, {"process_mid", c["plasma"]}, {"process_end", c["corona"]},
	}
	var b strings.Builder
	b.WriteString("# " + tm.Header + "\n")
	for _, item := range keys {
		fmt.Fprintf(&b, "theme[%s]=%q\n", item.k, item.val)
	}
	return b.String()
}

// RenderHyprland renders themes/hyprland/<name>.conf.
func RenderHyprland(tm *TokenMap, v Variant) string {
	c := v.C
	border := tm.Gradient.ActiveBorder
	lines := []string{"# " + tm.Header}
	for _, k := range CoreNames {
		lines = append(lines, fmt.Sprintf("$umbra_%s = rgb(%s)", k, Bare(c[k])))
	}
	activeLine := fmt.Sprintf("    col.active_border = rgba(%see) rgba(%see) %ddeg",
		Bare(c["ultraviolet"]), Bare(c["plasma"]), border.AngleDeg)
	if v.Kind == "dark" {
		activeLine = fmt.Sprintf("    col.active_border = rgba(%see) rgba(%see) %ddeg",
			Bare(border.From), Bare(border.To), border.AngleDeg)
	}
	lines = append(lines,
		"",
		"general {",
		activeLine,
		fmt.Sprintf("    col.inactive_border = rgba(%saa)", Bare(c["dusk"])),
		"}",
	)
	return strings.Join(lines, "\n") + "\n"
}

// RenderWaybar renders themes/waybar/<name>.css.
func RenderWaybar(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{"/* " + tm.Header + " */"}
	for _, k := range CoreNames {
		lines = append(lines, fmt.Sprintf("@define-color umbra_%s %s;", k, c[k]))
	}
	lines = append(lines, fmt.Sprintf("@define-color umbra_selection %s;", v.Sel))
	return strings.Join(lines, "\n") + "\n"
}

// RenderZsh renders themes/shell/colors*.zsh.
func RenderZsh(tm *TokenMap, v Variant) string {
	return fmt.Sprintf(`# %s
# Umbra colors for zsh tools (Phase 1, ADR 0013). Loaded by ~/.zshrc after fzf.zsh.

export FZF_DEFAULT_OPTS="${FZF_DEFAULT_OPTS:-} --color=%s"
export BAT_THEME="%s"
ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE="fg=%s"
`, tm.Header, FZFColors(v), BatName(v), v.Bright["black"])
}

// RenderFish renders themes/shell/colors*.fish.
func RenderFish(tm *TokenMap, v Variant) string {
	bareC := make(map[string]string, len(v.C))
	for k, val := range v.C {
		bareC[k] = Bare(val)
	}
	muted := Bare(v.Bright["black"])
	sel := Bare(v.Sel)
	lines := []string{
		"# " + tm.Header,
		"# Umbra colors for fish (theme only, ADR 0004; Phase 1, ADR 0013).",
		"",
		"set -g fish_color_normal " + bareC["starlight"],
		"set -g fish_color_command " + bareC["ion"],
		"set -g fish_color_keyword " + bareC["ultraviolet"],
		"set -g fish_color_quote " + bareC["ok"],
		"set -g fish_color_redirection " + bareC["plasma"],
		"set -g fish_color_end " + bareC["corona"],
		"set -g fish_color_error " + bareC["error"],
		"set -g fish_color_param " + bareC["starlight"],
		"set -g fish_color_comment " + bareC["ash"],
		"set -g fish_color_operator " + bareC["plasma"],
		"set -g fish_color_escape " + bareC["ion"],
		"set -g fish_color_autosuggestion " + muted,
		"set -g fish_color_selection --background=" + sel,
		"set -g fish_color_search_match --background=" + sel,
		"set -g fish_color_cancel " + bareC["error"],
		"set -g fish_pager_color_prefix " + bareC["ultraviolet"],
		"set -g fish_pager_color_completion " + bareC["starlight"],
		"set -g fish_pager_color_description " + bareC["ash"],
		"set -g fish_pager_color_progress " + bareC["ion"],
		"",
		fmt.Sprintf(`set -gx FZF_DEFAULT_OPTS "$FZF_DEFAULT_OPTS --color=%s"`, FZFColors(v)),
		fmt.Sprintf(`set -gx BAT_THEME "%s"`, BatName(v)),
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderBat renders themes/bat/Umbra*.tmTheme (XML plist).
func RenderBat(tm *TokenMap, v Variant) string {
	c := v.C
	setting := func(name, scope, fg, style string) string {
		parts := []string{
			fmt.Sprintf("\t\t\t<key>name</key>\n\t\t\t<string>%s</string>", name),
			fmt.Sprintf("\t\t\t<key>scope</key>\n\t\t\t<string>%s</string>", scope),
			"\t\t\t<key>settings</key>\n\t\t\t<dict>",
		}
		if fg != "" {
			parts = append(parts, fmt.Sprintf("\t\t\t\t<key>foreground</key>\n\t\t\t\t<string>%s</string>", fg))
		}
		if style != "" {
			parts = append(parts, fmt.Sprintf("\t\t\t\t<key>fontStyle</key>\n\t\t\t\t<string>%s</string>", style))
		}
		parts = append(parts, "\t\t\t</dict>")
		return "\t\t<dict>\n" + strings.Join(parts, "\n") + "\n\t\t</dict>"
	}

	scopes := []struct{ name, scope, fg, style string }{
		{"Comment", "comment", c["ash"], "italic"},
		{"String", "string", c["ok"], ""},
		{"Number, constant", "constant.numeric, constant.language, constant.character", c["corona"], ""},
		{"Keyword, storage", "keyword, storage", c["ultraviolet"], ""},
		{"Function", "entity.name.function, support.function", c["ion"], ""},
		{"Type, class", "entity.name.type, entity.name.class, support.type, support.class", c["link"], ""},
		{"Tag", "entity.name.tag", c["plasma"], ""},
		{"Attribute", "entity.other.attribute-name", c["corona"], ""},
		{"Variable", "variable", c["starlight"], ""},
		{"Invalid", "invalid", c["error"], ""},
		{"Heading", "markup.heading", c["plasma"], "bold"},
		{"Inserted", "markup.inserted", c["ok"], ""},
		{"Deleted", "markup.deleted", c["error"], ""},
		{"Changed", "markup.changed", c["corona"], ""},
		{"Link", "markup.underline.link", c["link"], "underline"},
	}

	generalPairs := []struct{ k, val string }{
		{"background", c["umbra"]},
		{"foreground", c["starlight"]},
		{"caret", v.Cursor},
		{"selection", v.Sel},
		{"lineHighlight", c["penumbra"]},
		{"gutterForeground", c["ash"]},
	}
	var genLines []string
	for _, g := range generalPairs {
		genLines = append(genLines, fmt.Sprintf("\t\t\t\t<key>%s</key>\n\t\t\t\t<string>%s</string>", g.k, g.val))
	}
	var bodyLines []string
	for _, s := range scopes {
		bodyLines = append(bodyLines, setting(s.name, s.scope, s.fg, s.style))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!-- %s -->
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>name</key>
	<string>%s</string>
	<key>settings</key>
	<array>
		<dict>
			<key>settings</key>
			<dict>
%s
			</dict>
		</dict>
%s
	</array>
</dict>
</plist>
`, tm.Header, BatName(v), strings.Join(genLines, "\n"), strings.Join(bodyLines, "\n"))
}
