package tokens

import (
	"fmt"
	"strings"
)

// RenderStarship renders Starship prompt config for a variant using the default eclipse style.
func RenderStarship(tm *TokenMap, v Variant) string {
	return RenderStarshipStyle(tm, v.Key, "eclipse")
}

// RenderStarshipStyle renders a Starship prompt config with all three Umbra color palettes
// (umbra, void, lux) and the selected layout style (eclipse, zen, capsule, or orbit; ADR 0069).
func RenderStarshipStyle(tm *TokenMap, activeVariantKey, style string) string {
	paletteKey := strings.ToLower(strings.TrimSpace(activeVariantKey))
	if paletteKey != "void" && paletteKey != "lux" {
		paletteKey = "umbra"
	}
	styleKey := strings.ToLower(strings.TrimSpace(style))
	if styleKey == "" {
		styleKey = "eclipse"
	}

	var palettes strings.Builder
	for _, v := range tm.OrderedVariants() {
		fmt.Fprintf(&palettes, "\n[palettes.%s]\n", v.Key)
		for _, name := range CoreNames {
			fmt.Fprintf(&palettes, "%s = %q\n", name, v.C[name])
		}
	}

	var body string
	switch styleKey {
	case "zen":
		body = renderZenStarship()
	case "capsule":
		body = renderCapsuleStarship()
	case "orbit":
		body = renderOrbitStarship()
	default:
		styleKey = "eclipse"
		body = renderEclipseStarship()
	}

	return fmt.Sprintf(`# %s
# Umbra Starship prompt (style: %s, ADR 0069); colors come from the palettes below.
"$schema" = 'https://starship.rs/config-schema.json'

palette = %q
add_newline = true
command_timeout = 500

%s
%s`, tm.Header, styleKey, paletteKey, body, palettes.String())
}

type starshipLang struct {
	name, color, fmtStr string
}

var starshipLangColors = []struct{ name, color string }{
	{"golang", "ion"},
	{"nodejs", "ok"},
	{"python", "corona"},
	{"rust", "error"},
}

func starshipLangBlocks(langs []starshipLang, styleSuffix, formatTmpl string) string {
	var b strings.Builder
	for _, l := range langs {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		f := l.fmtStr
		if f == "" {
			f = fmt.Sprintf(formatTmpl, "$symbol($version)")
		}
		fmt.Fprintf(&b, "[%s]\nstyle = %q\nformat = %q", l.name, l.color+styleSuffix, f)
	}
	return b.String()
}

func standardLangs(styleSuffix, formatTmpl string, pythonVer string) string {
	langs := make([]starshipLang, 0, len(starshipLangColors))
	for _, c := range starshipLangColors {
		f := ""
		if c.name == "python" && pythonVer != "" {
			f = fmt.Sprintf(formatTmpl, pythonVer)
		}
		langs = append(langs, starshipLang{name: c.name, color: c.color, fmtStr: f})
	}
	return starshipLangBlocks(langs, styleSuffix, formatTmpl)
}

// renderZenStarship follows Starship's pure-preset: line 1 says where you are and what git and the
// last command have to say, line 2 is the venv and the symbol; nothing is on the right.
func renderZenStarship() string {
	return `format = """
$username$hostname$directory$git_branch$git_state$git_status$cmd_duration
$python$character"""
right_format = ""

[username]
style_user = "ash"
style_root = "error"
show_always = false
format = "[$user]($style) "

[hostname]
ssh_only = true
style = "ash"
format = "[@$hostname]($style) "

[character]
success_symbol = "[❯](bold ultraviolet)"
error_symbol = "[❯](bold error)"
vimcmd_symbol = "[❮](bold ion)"

[directory]
style = "bold starlight"
read_only = " ro"
read_only_style = "error"
truncation_length = 3
truncation_symbol = "…/"
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ash"
symbol = ""
format = "[$branch]($style) "

[git_state]
style = "corona"
format = '([$state( $progress_current/$progress_total)]($style) )'

# One * for any change: the zero-width values only say that there is one.
[git_status]
style = "ion"
conflicted = "\u200B"
untracked = "\u200B"
modified = "\u200B"
staged = "\u200B"
renamed = "\u200B"
deleted = "\u200B"
stashed = ""
ahead = "⇡"
behind = "⇣"
diverged = "⇕"
format = '([(*$conflicted$untracked$modified$staged$renamed$deleted)$ahead_behind]($style) )'

[cmd_duration]
style = "corona"
min_time = 2000
format = "[$duration]($style) "

[python]
style = "ash"
format = '([\($virtualenv\) ]($style))'`
}

func renderCapsuleStarship() string {
	langs := standardLangs(" bg:penumbra", "[](penumbra)[%s]($style)[](penumbra) ", "")
	return `format = """
[](dusk)$directory[](dusk) $git_branch$git_status$golang$nodejs$python$rust
$character"""
right_format = """$cmd_duration"""

[character]
success_symbol = "[❯](bold plasma)"
error_symbol = "[❯](bold error)"
vimcmd_symbol = "[❮](bold ion)"

[directory]
style = "bold starlight bg:dusk"
read_only_style = "error bg:dusk"
truncation_length = 2
format = "[󰉋 $path]($style)[$read_only]($read_only_style)"

[git_branch]
style = "bold ultraviolet bg:penumbra"
symbol = " "
format = "[](penumbra)[$symbol$branch]($style)[](penumbra) "

[git_status]
style = "corona bg:penumbra"
format = "([](penumbra)[$all_status$ahead_behind]($style)[](penumbra) )"

` + langs + `

[cmd_duration]
style = "ash bg:penumbra"
min_time = 2000
format = "[](penumbra)[󱎫 $duration]($style)[](penumbra)"`
}

func renderOrbitStarship() string {
	langs := standardLangs("", "[· %s]($style) ", "")
	return `format = """${env_var.UMBRA_MODE}$directory$git_branch$git_status$golang$nodejs$python$rust$character"""
right_format = """$cmd_duration"""

[env_var.UMBRA_MODE]
variable = "UMBRA_MODE"
default = ""
style = "bold corona"
format = "[[\\[$env_value\\]]]($style) "

[character]
success_symbol = "[❯](bold plasma)"
error_symbol = "[✗](bold error)"
vimcmd_symbol = "[❮](bold ion)"

[directory]
style = "bold starlight"
read_only_style = "error"
truncation_length = 2
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ultraviolet"
format = "[· $symbol$branch]($style) "

[git_status]
style = "corona"
format = "([$all_status$ahead_behind]($style) )"

` + langs + `

[cmd_duration]
style = "ash"
min_time = 2000
format = "[$duration]($style)"`
}

func renderEclipseStarship() string {
	langs := standardLangs("", "[%s]($style) ", "$symbol$pyenv_prefix($version)")
	return `format = """
[┏━ ](bold ultraviolet)$username$hostname$directory$git_branch$git_status$golang$nodejs$python$rust$docker_context$kubernetes
[┗━ ](bold ultraviolet)$character"""
right_format = """$cmd_duration"""

[character]
success_symbol = "[➜](bold plasma)"
error_symbol = "[✗](bold error)"
vimcmd_symbol = "[←](bold ion)"

[username]
style_user = "ion"
style_root = "bold error"
format = "[$user]($style)@"

[hostname]
ssh_only = true
style = "ash"
format = "[$hostname]($style) "

[directory]
style = "bold starlight"
read_only_style = "error"
truncation_length = 3
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ultraviolet"
format = "[$symbol$branch]($style) "

[git_status]
style = "corona"
format = "([$all_status$ahead_behind]($style) )"

` + langs + `

[docker_context]
style = "link"
format = "[$symbol$context]($style) "

[kubernetes]
disabled = false
style = "plasma"
format = '[$symbol$context( \($namespace\))]($style) '

[cmd_duration]
style = "ash"
min_time = 2000
format = "[$duration]($style)"`
}
