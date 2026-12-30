package runtime

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
)

type shellInitSpec struct {
	name string
	cmd  string
	args []string
}

var fishInitSpecs = []shellInitSpec{
	{name: "mise", cmd: "mise", args: []string{"activate", "fish"}},
	{name: "starship", cmd: "starship", args: []string{"init", "fish"}},
	{name: "zoxide", cmd: "zoxide", args: []string{"init", "fish"}},
	{name: "carapace", cmd: "carapace", args: []string{"_carapace", "fish"}},
}

var zshInitSpecs = []shellInitSpec{
	{name: "mise", cmd: "mise", args: []string{"activate", "zsh"}},
	{name: "starship", cmd: "starship", args: []string{"init", "zsh"}},
	{name: "zoxide", cmd: "zoxide", args: []string{"init", "zsh"}},
	{name: "carapace", cmd: "carapace", args: []string{"_carapace", "zsh"}},
}

// shellCacheDir returns ~/.cache/umbra/shell under homeDir.
func shellCacheDir(homeDir string) string {
	return filepath.Join(homeDir, ".cache", "umbra", "shell")
}

// RefreshShellCache pre-generates version-keyed init/completion scripts for fish and zsh under
// ~/.cache/umbra/shell/ when the corresponding tools are present on PATH (ADR 0067). It skips
// tools that are absent or fail to emit output, and never fails a setup run.
func RefreshShellCache(ctx context.Context, r providers.Runner, homeDir string, force bool) int {
	if strings.TrimSpace(homeDir) == "" {
		return 0
	}
	dir := shellCacheDir(homeDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0
	}
	stampPath := filepath.Join(dir, "versions.json")
	stamps := map[string]string{}
	if !force {
		if raw, err := os.ReadFile(stampPath); err == nil {
			_ = json.Unmarshal(raw, &stamps)
		}
	}

	written := 0
	update := func(ext string, specs []shellInitSpec) {
		for _, sp := range specs {
			if !r.LookPath(sp.cmd) {
				continue
			}
			verOut, err := providers.RunStdout(r, ctx, sp.cmd, "--version")
			if err != nil {
				continue
			}
			ver := strings.TrimSpace(strings.Split(verOut, "\n")[0])
			if ver == "" {
				continue
			}
			key := sp.name + "." + ext
			dest := filepath.Join(dir, key)
			if !force && stamps[key] == ver {
				if fi, statErr := os.Stat(dest); statErr == nil && fi.Size() > 0 {
					continue
				}
			}
			initOut, err := providers.RunStdout(r, ctx, sp.cmd, sp.args...)
			if err != nil || strings.TrimSpace(initOut) == "" {
				continue
			}
			tmp := dest + ".tmp"
			if err := os.WriteFile(tmp, []byte(initOut), 0o644); err != nil {
				continue
			}
			if err := os.Rename(tmp, dest); err != nil {
				_ = os.Remove(tmp)
				continue
			}
			stamps[key] = ver
			written++
		}
	}

	update("fish", fishInitSpecs)
	update("zsh", zshInitSpecs)

	if raw, err := json.MarshalIndent(stamps, "", "  "); err == nil {
		tmp := stampPath + ".tmp"
		if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err == nil {
			_ = os.Rename(tmp, stampPath)
		}
	}
	return written
}

// refreshShellArtifacts regenerates both version-keyed shell init caches and command hints.
func (e *engine) refreshShellArtifacts(ctx context.Context, r providers.Runner, homeDir string) {
	RefreshShellCache(ctx, r, homeDir, false)
	_ = RefreshCommandHints(homeDir, e.bundle.Tools.Tools)
}
