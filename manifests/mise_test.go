package manifests_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/manifests"
)

type toolSpec struct {
	MisePkg string   `json:"mise_pkg"`
	Targets []string `json:"targets"`
}

func catalog(t *testing.T) []toolSpec {
	t.Helper()
	b, err := manifests.FS.ReadFile("tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Tools []toolSpec }
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c.Tools
}

// name and request the way mise.toml writes them: "node@lts" -> node = "lts".
func request(pkg string) (string, string) { return providers.MiseTarget(pkg) }

// mise.toml is what scripts/mise-lock.sh locks, and tools.json is what the engine installs:
// they must name the same tools with the same requests, in the same order.
func TestMiseTomlMatchesTheToolCatalog(t *testing.T) {
	b, err := manifests.FS.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	inTools := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			inTools = line == "[tools]"
		case inTools:
			k, v, _ := strings.Cut(line, "=")
			got = append(got, strings.Trim(strings.TrimSpace(k), `"`)+"="+strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
	for _, tool := range catalog(t) {
		n, r := request(tool.MisePkg)
		want = append(want, n+"="+r)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("mise.toml [tools]:\n  %v\ntools.json mise_pkg:\n  %v", got, want)
	}
}

// The platforms `scripts/mise-lock.sh` locks, by the targets a tool declares.
var platformsByTarget = map[string][]string{
	"linux-native": {"linux-x64", "linux-arm64"},
	"wsl":          {"linux-x64", "linux-arm64"},
	"omarchy":      {"linux-x64", "linux-arm64"},
	"macos":        {"macos-x64", "macos-arm64"},
	"windows":      {"windows-x64"},
}

// ADR 0060: once mise.lock is generated it must lock every tool, and a tool locked by URL
// must have a URL for every platform it targets; otherwise `mise install --locked` fails there.
// A lock with no tools is the placeholder before the first `scripts/mise-lock.sh`.
func TestMiseLockIsComplete(t *testing.T) {
	b, err := manifests.FS.ReadFile("mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := providers.ParseMiseLock(b)
	if err != nil {
		t.Fatal(err)
	}
	if lock.Version() == "" {
		t.Fatal("mise.lock has no lockfile_version")
	}
	if len(lock.Tools()) == 0 {
		t.Skip("mise.lock is not generated yet: run scripts/mise-lock.sh")
	}
	tools := catalog(t)
	names := map[string]bool{}
	for _, tool := range tools {
		name, _ := request(tool.MisePkg)
		names[name] = true
		if !lock.Has(name) {
			t.Errorf("%s is not in mise.lock: run scripts/mise-lock.sh", name)
			continue
		}
		have := lock.Platforms(name)
		if len(have) == 0 {
			continue // a backend that locks only the version (rust, npm: tools)
		}
		targets := tool.Targets
		if len(targets) == 0 {
			targets = []string{"linux-native", "macos", "windows"}
		}
		for _, target := range targets {
			for _, p := range platformsByTarget[target] {
				if !slices.Contains(have, p) {
					t.Errorf("mise.lock has no %s URL for %s", p, name)
				}
			}
		}
	}
	for _, name := range lock.Tools() {
		if !names[name] {
			t.Errorf("mise.lock has %s, which mise.toml no longer asks for", name)
		}
	}
}

// D29: every fish plugin is pinned to a tag on codeload, with a content checksum that
// scripts/fish-pins.sh fills in.
func TestFishPinsAreComplete(t *testing.T) {
	b, err := manifests.FS.ReadFile("fish.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Plugins []struct{ Repo, Ref, URL, SHA256 string }
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	var repos []string
	for _, p := range doc.Plugins {
		repos = append(repos, p.Repo+"@"+p.Ref)
		if want := "https://codeload.github.com/" + p.Repo + "/tar.gz/refs/tags/" + p.Ref; p.URL != want {
			t.Errorf("%s: url = %q, want %q", p.Repo, p.URL, want)
		}
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(p.SHA256) {
			t.Errorf("%s: sha256 %q is not 64 hex characters: run scripts/fish-pins.sh", p.Repo, p.SHA256)
		}
	}
	want := []string{
		"jorgebucaran/fisher@4.4.8",
		"PatrickF1/fzf.fish@v11.0",
		"jorgebucaran/autopair.fish@1.0.4",
		"meaningful-ooo/sponge@1.1.0",
		"nickeb96/puffer-fish@v1.1.0",
		"gazorby/fish-abbreviation-tips@v0.7.0",
		"franciscolourenco/done@1.21.1",
	}
	if !slices.Equal(repos, want) {
		t.Fatalf("plugins = %v, want %v", repos, want)
	}
}

func TestZshPinsAreComplete(t *testing.T) {
	b, err := manifests.FS.ReadFile("zsh.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Plugins []struct {
			Repo   string `json:"repo"`
			Ref    string `json:"ref"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	var repos []string
	for _, p := range doc.Plugins {
		repos = append(repos, p.Repo+"@"+p.Ref)
		want := "https://codeload.github.com/" + p.Repo + "/tar.gz/refs/tags/" + p.Ref
		if p.URL != want {
			t.Errorf("%s: url = %q, want %q", p.Repo, p.URL, want)
		}
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(p.SHA256) {
			t.Errorf("%s: sha256 %q is not 64 hex characters: run scripts/zsh-pins.sh", p.Repo, p.SHA256)
		}
	}
	want := []string{
		"mattmc3/antidote@v2.4.0",
		"Aloxaf/fzf-tab@v1.3.0",
		"zsh-users/zsh-completions@0.36.0",
		"zsh-users/zsh-autosuggestions@v0.7.1",
		"zdharma-continuum/fast-syntax-highlighting@v1.56",
	}
	if !slices.Equal(repos, want) {
		t.Fatalf("zsh plugins = %v, want %v", repos, want)
	}
}

type loginSpec struct {
	ID         string   `json:"id"`
	Login      []string `json:"login"`
	LoginCheck []string `json:"login_check"`
}

// A login is a command the person runs: its first word is the tool's own command, and a check
// has no more than the command to run.
func TestLoginsAreKnownTools(t *testing.T) {
	b, err := manifests.FS.ReadFile("tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Tools []struct {
			loginSpec
			Command string `json:"command"`
		}
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range c.Tools {
		if len(tool.Login) == 0 {
			if len(tool.LoginCheck) != 0 {
				t.Errorf("%s: login_check without login", tool.ID)
			}
			continue
		}
		have[tool.ID] = true
		if tool.Login[0] != tool.Command {
			t.Errorf("%s: login %v does not run %s", tool.ID, tool.Login, tool.Command)
		}
		if len(tool.LoginCheck) > 0 && tool.LoginCheck[0] != tool.Command {
			t.Errorf("%s: login_check %v does not run %s", tool.ID, tool.LoginCheck, tool.Command)
		}
	}
	for _, id := range []string{"gh", "claude", "copilot", "opencode"} {
		if !have[id] {
			t.Errorf("%s has no login", id)
		}
	}
}

// The npm tools' aube lock sidecars ship with mise.lock: `mise install --locked` fails without them.
func TestMiseLockSidecarsAreShipped(t *testing.T) {
	lock, err := providers.LoadMiseLock(manifests.FS, "mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	withAube := 0
	for _, tool := range lock.Tools() {
		files := lock.Sidecars(tool)
		if files == nil {
			continue
		}
		withAube++
		var haveLock, havePkg bool
		for p := range files {
			haveLock = haveLock || strings.HasSuffix(p, "/aube-lock.yaml")
			havePkg = havePkg || strings.HasSuffix(p, "/package.json")
		}
		if !haveLock || !havePkg {
			t.Errorf("%s: sidecars %v lack aube-lock.yaml or package.json", tool, len(files))
		}
	}
	if withAube == 0 {
		t.Fatal("no tool has an aube entry")
	}
}

// A vfox plugin runs its own download code and may call the GitHub API even with the lock, so
// the lock never uses one.
func TestNoToolUsesAVfoxBackend(t *testing.T) {
	b, err := manifests.FS.ReadFile("mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "backend") && strings.Contains(line, `"vfox:`) {
			t.Errorf("mise.lock:%d uses a vfox backend: %s", i+1, strings.TrimSpace(line))
		}
	}
}
