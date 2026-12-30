package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/manifests"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// realCatalog is the embedded tools.json, the catalog people install from.
func realCatalog(t *testing.T) ToolCatalog {
	t.Helper()
	b, err := manifests.FS.ReadFile("tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var c ToolCatalog
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func realMode(t *testing.T, m umbra.Mode) ModeManifest {
	t.Helper()
	b, err := manifests.FS.ReadFile("modes/" + string(m) + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var mm ModeManifest
	if err := json.Unmarshal(b, &mm); err != nil {
		t.Fatal(err)
	}
	return mm
}

func resolve(t *testing.T, mode umbra.Mode, p umbra.Profile, d umbra.ToolDelta) []string {
	t.Helper()
	got, err := ResolveTools(realCatalog(t), realMode(t, mode), p, d)
	if err != nil {
		t.Fatalf("ResolveTools(%s, %s, %+v): %v", mode, p, d, err)
	}
	return got
}

func isSubset(a, b []string) bool {
	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}
	return true
}

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

func TestProfilesNest(t *testing.T) {
	minimal := resolve(t, umbra.ModePersonal, umbra.ProfileMinimal, umbra.ToolDelta{})
	def := resolve(t, umbra.ModePersonal, umbra.ProfileDefault, umbra.ToolDelta{})
	full := resolve(t, umbra.ModePersonal, umbra.ProfileFull, umbra.ToolDelta{})
	if !isSubset(minimal, def) || !isSubset(def, full) {
		t.Fatalf("profiles do not nest:\n minimal %v\n default %v\n full %v", minimal, def, full)
	}
	var all []string
	for _, tool := range realCatalog(t).Tools {
		all = append(all, tool.ID)
	}
	if !slices.Equal(full, all) {
		t.Fatalf("full = %v, want every catalog id %v", full, all)
	}
}

func TestMinimalProfile(t *testing.T) {
	got := resolve(t, umbra.ModePersonal, umbra.ProfileMinimal, umbra.ToolDelta{})
	want := []string{"starship", "ripgrep", "fd", "bat", "eza", "fzf", "zoxide", "gh", "tealdeer", "delta", "carapace"}
	if !slices.Equal(got, want) {
		t.Fatalf("minimal = %v, want %v", got, want)
	}
}

func TestDefaultAddsDevAndAI(t *testing.T) {
	minimal := resolve(t, umbra.ModePersonal, umbra.ProfileMinimal, umbra.ToolDelta{})
	def := resolve(t, umbra.ModePersonal, umbra.ProfileDefault, umbra.ToolDelta{})
	want := append(slices.Clone(minimal), "just", "lazygit", "fastfetch", "neovim", "zellij", "node", "pnpm", "uv", "jq", "yq", "btop", "glow", "claude", "copilot")
	if !slices.Equal(sorted(def), sorted(want)) {
		t.Fatalf("default = %v, want %v", sorted(def), sorted(want))
	}
	cat := realCatalog(t).Tools
	if n := len(cat); n < 3 || cat[n-3].ID != "opencode" || cat[n-2].ID != "claude" || cat[n-1].ID != "copilot" {
		t.Fatalf("tools.json must end with opencode, claude, copilot")
	}
}

func TestResolveAddsRequires(t *testing.T) {
	got := resolve(t, umbra.ModePersonal, umbra.ProfileMinimal, umbra.ToolDelta{Add: []string{"claude"}})
	n, c := slices.Index(got, "node"), slices.Index(got, "claude")
	if n < 0 || c < 0 || n > c {
		t.Fatalf("minimal + claude = %v, want node before claude", got)
	}
}

func resolveErr(t *testing.T, mode umbra.Mode, p umbra.Profile, d umbra.ToolDelta, want string) {
	t.Helper()
	_, err := ResolveTools(realCatalog(t), realMode(t, mode), p, d)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("ResolveTools(%s, %s, %+v) err = %v, want it to contain %q", mode, p, d, err, want)
	}
}

func TestResolveRefusesUnknownTool(t *testing.T) {
	resolveErr(t, umbra.ModePersonal, umbra.ProfileDefault, umbra.ToolDelta{Add: []string{"nope"}}, `unknown tool "nope"`)
	resolveErr(t, umbra.ModePersonal, umbra.ProfileDefault, umbra.ToolDelta{Remove: []string{"nope"}}, `unknown tool "nope"`)
}

func TestResolveRefusesWorkBlockedTool(t *testing.T) {
	resolveErr(t, umbra.ModeWork, umbra.ProfileDefault, umbra.ToolDelta{Add: []string{"opencode"}}, "not allowed in work Mode")
}

func TestResolveRefusesRemovingARequirement(t *testing.T) {
	resolveErr(t, umbra.ModePersonal, umbra.ProfileDefault, umbra.ToolDelta{Remove: []string{"node"}}, `"node" is required by`)
}

// The full profile in work Mode leaves out what the Mode blocks instead of failing: only an
// explicit Add of a blocked tool is an error.
func TestWorkFullProfileLeavesOutBlockedTools(t *testing.T) {
	got := resolve(t, umbra.ModeWork, umbra.ProfileFull, umbra.ToolDelta{})
	if slices.Contains(got, "opencode") {
		t.Fatalf("work full = %v, must not contain opencode", got)
	}
	if !slices.Contains(got, "claude") {
		t.Fatalf("work full = %v, want claude (work-safe)", got)
	}
}

func TestEveryToolHasCategoryProfilesAndBothDescriptions(t *testing.T) {
	categories := []string{"prompt-shell", "dev", "kubernetes", "ai"}
	profiles := []string{"minimal", "default", "full"}
	for _, tool := range realCatalog(t).Tools {
		if !slices.Contains(categories, tool.Category) {
			t.Errorf("%s: category %q, want one of %v", tool.ID, tool.Category, categories)
		}
		if !isSubset(tool.Profiles, profiles) || !slices.Contains(tool.Profiles, "full") {
			t.Errorf("%s: profiles %v, want a subset of %v containing full", tool.ID, tool.Profiles, profiles)
		}
		if tool.Description == "" || tool.DescriptionES == "" {
			t.Errorf("%s: needs description and description_es", tool.ID)
		}
	}
}

// nil means "no explicit list" to the planner, so removing everything must give an empty list.
func TestResolveRemovingEverythingIsEmptyNotNil(t *testing.T) {
	minimal := resolve(t, umbra.ModePersonal, umbra.ProfileMinimal, umbra.ToolDelta{})
	got := resolve(t, umbra.ModePersonal, umbra.ProfileMinimal, umbra.ToolDelta{Remove: minimal})
	if got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want an empty, non-nil list", got)
	}
}
