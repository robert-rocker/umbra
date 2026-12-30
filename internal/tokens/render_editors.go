package tokens

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// RenderNvim renders the single multi-variant Neovim Lua colorscheme.
func RenderNvim(tm *TokenMap) string {
	var tables, term []string
	for _, v := range tm.OrderedVariants() {
		parts := make([]string, 0, len(CoreNames)+3)
		for _, k := range CoreNames {
			parts = append(parts, fmt.Sprintf("%s = %q", k, v.C[k]))
		}
		parts = append(parts,
			fmt.Sprintf("sel = %q", v.Sel),
			fmt.Sprintf("cursor = %q", v.Cursor),
			fmt.Sprintf("kind = %q", v.Kind),
		)
		tables = append(tables, "  "+v.Key+" = { "+strings.Join(parts, ", ")+" },")

		tvals := make([]string, 0, 16)
		for _, n := range tm.ANSIOrder {
			tvals = append(tvals, fmt.Sprintf("%q", v.ANSI[n]))
		}
		for _, n := range tm.ANSIOrder {
			tvals = append(tvals, fmt.Sprintf("%q", v.Bright[n]))
		}
		term = append(term, "  "+v.Key+" = { "+strings.Join(tvals, ", ")+" },")
	}

	return fmt.Sprintf(`-- %s
-- Umbra for Neovim. Variants: umbra, void, lux (set vim.g.umbra_variant before :colorscheme umbra).
local variants = {
%s
}
local terminal = {
%s
}
local name = vim.g.umbra_variant
if not variants[name] then name = "umbra" end
local c = variants[name]
vim.cmd("highlight clear")
if vim.fn.exists("syntax_on") == 1 then vim.cmd("syntax reset") end
vim.o.background = c.kind == "light" and "light" or "dark"
vim.g.colors_name = "umbra"
local function hi(group, spec) vim.api.nvim_set_hl(0, group, spec) end
hi("Normal", { fg = c.starlight, bg = c.umbra })
hi("NormalFloat", { fg = c.starlight, bg = c.penumbra })
hi("FloatBorder", { fg = c.dusk, bg = c.penumbra })
hi("CursorLine", { bg = c.penumbra })
hi("CursorLineNr", { fg = c.ultraviolet, bold = true })
hi("LineNr", { fg = c.ash })
hi("Visual", { bg = c.sel })
hi("Search", { fg = c.umbra, bg = c.corona })
hi("IncSearch", { fg = c.umbra, bg = c.plasma })
hi("Cursor", { fg = c.umbra, bg = c.cursor })
hi("Pmenu", { fg = c.starlight, bg = c.penumbra })
hi("PmenuSel", { fg = c.starlight, bg = c.sel })
hi("StatusLine", { fg = c.starlight, bg = c.penumbra })
hi("StatusLineNC", { fg = c.ash, bg = c.penumbra })
hi("WinSeparator", { fg = c.dusk })
hi("VertSplit", { fg = c.dusk })
hi("Comment", { fg = c.ash, italic = true })
hi("String", { fg = c.ok })
hi("Number", { fg = c.corona })
hi("Constant", { fg = c.corona })
hi("Keyword", { fg = c.ultraviolet })
hi("Statement", { fg = c.ultraviolet })
hi("Function", { fg = c.ion })
hi("Type", { fg = c.link })
hi("Identifier", { fg = c.starlight })
hi("Special", { fg = c.plasma })
hi("PreProc", { fg = c.plasma })
hi("Title", { fg = c.plasma, bold = true })
hi("Underlined", { fg = c.link, underline = true })
hi("Error", { fg = c.error })
hi("ErrorMsg", { fg = c.error })
hi("WarningMsg", { fg = c.corona })
hi("DiagnosticError", { fg = c.error })
hi("DiagnosticWarn", { fg = c.corona })
hi("DiagnosticInfo", { fg = c.ion })
hi("DiagnosticHint", { fg = c.ash })
hi("DiffAdd", { fg = c.ok })
hi("DiffDelete", { fg = c.error })
hi("DiffChange", { fg = c.corona })
for i, color in ipairs(terminal[name]) do vim.g["terminal_color_" .. (i - 1)] = color end
`, tm.Header, strings.Join(tables, "\n"), strings.Join(term, "\n"))
}

// RenderVSCodePackage renders themes/vscode/package.json.
func RenderVSCodePackage(tm *TokenMap) string {
	type themeEntry struct {
		Label   string `json:"label"`
		UITheme string `json:"uiTheme"`
		Path    string `json:"path"`
	}
	type contributes struct {
		Themes []themeEntry `json:"themes"`
	}
	type engines struct {
		VSCode string `json:"vscode"`
	}
	type vscodePkg struct {
		Name        string      `json:"name"`
		DisplayName string      `json:"displayName"`
		Description string      `json:"description"`
		Version     string      `json:"version"`
		Publisher   string      `json:"publisher"`
		License     string      `json:"license"`
		Engines     engines     `json:"engines"`
		Categories  []string    `json:"categories"`
		Contributes contributes `json:"contributes"`
	}

	var entries []themeEntry
	for _, v := range tm.OrderedVariants() {
		uiTheme := "vs-dark"
		if v.Kind == "light" {
			uiTheme = "vs"
		}
		entries = append(entries, themeEntry{
			Label:   v.Label,
			UITheme: uiTheme,
			Path:    fmt.Sprintf("./themes/%s-color-theme.json", v.Name),
		})
	}
	pkg := vscodePkg{
		Name:        "umbra-theme",
		DisplayName: "Umbra",
		Description: "Umbra color themes: umbra, void, lux. " + tm.Header,
		Version:     tm.Version,
		Publisher:   "umbra",
		License:     "MIT",
		Engines:     engines{VSCode: "^1.70.0"},
		Categories:  []string{"Themes"},
		Contributes: contributes{Themes: entries},
	}
	return marshalIndentedJSON(pkg)
}

type orderedKV struct {
	Key string
	Val string
}

type orderedStringMap []orderedKV

func (m orderedStringMap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range m {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := json.Marshal(kv.Key)
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(kv.Val)
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// RenderVSCodeTheme renders themes/vscode/themes/<name>-color-theme.json.
func RenderVSCodeTheme(tm *TokenMap, v Variant) string {
	c := v.C
	sideBg := c["penumbra"]
	if v.Kind == "dark" {
		sideBg = c["void"]
	}
	colors := orderedStringMap{
		{"editor.background", c["umbra"]},
		{"editor.foreground", c["starlight"]},
		{"editor.lineHighlightBackground", c["penumbra"]},
		{"editor.selectionBackground", v.Sel},
		{"editorCursor.foreground", v.Cursor},
		{"editorLineNumber.foreground", c["ash"]},
		{"editorLineNumber.activeForeground", c["ultraviolet"]},
		{"sideBar.background", sideBg},
		{"sideBar.foreground", c["starlight"]},
		{"activityBar.background", sideBg},
		{"activityBar.foreground", c["starlight"]},
		{"activityBarBadge.background", c["plasma"]},
		{"activityBarBadge.foreground", c["umbra"]},
		{"statusBar.background", c["penumbra"]},
		{"statusBar.foreground", c["starlight"]},
		{"titleBar.activeBackground", c["penumbra"]},
		{"titleBar.activeForeground", c["starlight"]},
		{"tab.activeBackground", c["umbra"]},
		{"tab.inactiveBackground", c["penumbra"]},
		{"tab.activeForeground", c["starlight"]},
		{"tab.inactiveForeground", c["ash"]},
		{"focusBorder", c["ultraviolet"]},
		{"panel.border", c["dusk"]},
		{"editorGroup.border", c["dusk"]},
		{"button.background", c["ultraviolet"]},
		{"button.foreground", c["umbra"]},
		{"textLink.foreground", c["link"]},
		{"errorForeground", c["error"]},
		{"terminal.background", c["umbra"]},
		{"terminal.foreground", c["starlight"]},
	}
	for _, n := range tm.ANSIOrder {
		capName := strings.ToUpper(n[:1]) + n[1:]
		colors = append(colors,
			orderedKV{"terminal.ansi" + capName, v.ANSI[n]},
			orderedKV{"terminal.ansiBright" + capName, v.Bright[n]},
		)
	}

	type tokSettings struct {
		Foreground string `json:"foreground"`
		FontStyle  string `json:"fontStyle,omitempty"`
	}
	type tokRule struct {
		Scope    []string    `json:"scope"`
		Settings tokSettings `json:"settings"`
	}
	tok := func(scope []string, fg, style string) tokRule {
		return tokRule{Scope: scope, Settings: tokSettings{Foreground: fg, FontStyle: style}}
	}
	tokenColors := []tokRule{
		tok([]string{"comment"}, c["ash"], "italic"),
		tok([]string{"string"}, c["ok"], ""),
		tok([]string{"constant.numeric", "constant.language", "constant.character"}, c["corona"], ""),
		tok([]string{"keyword", "storage"}, c["ultraviolet"], ""),
		tok([]string{"entity.name.function", "support.function"}, c["ion"], ""),
		tok([]string{"entity.name.type", "entity.name.class", "support.type", "support.class"}, c["link"], ""),
		tok([]string{"entity.name.tag"}, c["plasma"], ""),
		tok([]string{"entity.other.attribute-name"}, c["corona"], ""),
		tok([]string{"variable"}, c["starlight"], ""),
		tok([]string{"invalid"}, c["error"], ""),
		tok([]string{"markup.heading"}, c["plasma"], "bold"),
		tok([]string{"markup.underline.link"}, c["link"], "underline"),
	}

	type vscodeDoc struct {
		Name        string           `json:"name"`
		Type        string           `json:"type"`
		Colors      orderedStringMap `json:"colors"`
		TokenColors []tokRule        `json:"tokenColors"`
	}
	return marshalIndentedJSON(vscodeDoc{
		Name:        v.Label,
		Type:        v.Kind,
		Colors:      colors,
		TokenColors: tokenColors,
	})
}
