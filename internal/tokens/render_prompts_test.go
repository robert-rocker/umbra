package tokens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadTestTokens(t *testing.T) *TokenMap {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "brand", "tokens", "umbra.json"))
	if err != nil {
		t.Fatal(err)
	}
	tm, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

// zen is Starship's pure-preset with Umbra's colors: where and git on line 1, the symbol on
// line 2, nothing on the right.
func TestZenFollowsPure(t *testing.T) {
	out := RenderStarshipStyle(loadTestTokens(t), "umbra", "zen")
	for _, want := range []string{
		"add_newline = true\n",
		"format = \"\"\"\n$username$hostname$directory$git_branch$git_state$git_status$cmd_duration\n$python$character\"\"\"\nright_format = \"\"\n",
		"style_root = \"error\"\nshow_always = false\n",
		"ssh_only = true\n",
		"success_symbol = \"[❯](bold ultraviolet)\"\nerror_symbol = \"[❯](bold error)\"\nvimcmd_symbol = \"[❮](bold ion)\"\n",
		"ahead = \"⇡\"\nbehind = \"⇣\"\ndiverged = \"⇕\"\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("zen lacks %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "add_newline"); n != 1 {
		t.Errorf("add_newline is set %d times: starship refuses the file", n)
	}
	for _, runtime := range []string{"golang", "nodejs", "rust", "$version"} {
		if strings.Contains(out, runtime) {
			t.Errorf("zen shows %s", runtime)
		}
	}
}

// bootstrap.ps1 writes starship.toml on Windows without umbra.exe: it holds a copy of each style.
func TestBootstrapHasTheSamePrompts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "config", "powershell", "bootstrap.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	ps := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for style, body := range map[string]string{
		"zen": renderZenStarship(), "capsule": renderCapsuleStarship(), "orbit": renderOrbitStarship(), "eclipse": renderEclipseStarship(),
	} {
		body = strings.NewReplacer(`\ue0b6`, "\ue0b6", `\ue0b4`, "\ue0b4").Replace(body) // %q's escapes: the same TOML
		if !strings.Contains(ps, "@'\n"+body+"\n'@") {
			t.Errorf("bootstrap.ps1's %s prompt is not render_prompts.go's", style)
		}
	}
}
