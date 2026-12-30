package runtime

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/robert-rocker/umbra/internal/domain"
)

var curatedShellHints = map[string]string{
	"umbra": "Umbra developer environment CLI",
	"um":    "Umbra developer environment CLI (short alias)",
	"ll":    "Long directory listing with icons and git status",
	"la":    "Long directory listing including hidden files",
	"lt":    "Tree directory listing (2 levels)",
	"mkcd":  "Create a directory and cd into it",
	"g":     "Git abbreviation",
	"lg":    "Open Lazygit terminal UI",
	"pn":    "pnpm package manager abbreviation",
}

// RefreshCommandHints builds <homeDir>/.cache/umbra/cmd-hints.tsv (<cmd>\t<summary>) from
// Umbra's tool catalog, core CLI/ergonomics entries, and any locally cached tealdeer pages.
func RefreshCommandHints(homeDir string, tools []domain.ToolSpec) error {
	if homeDir == "" {
		return nil
	}
	hints := make(map[string]string, len(tools)+len(curatedShellHints)+64)
	for cmd, desc := range curatedShellHints {
		hints[cmd] = cleanHint(desc)
	}
	for _, spec := range tools {
		cmd := strings.TrimSpace(spec.Command)
		if cmd == "" {
			cmd = strings.TrimSpace(spec.ID)
		}
		if cmd == "" || strings.TrimSpace(spec.Description) == "" {
			continue
		}
		hints[cmd] = cleanHint(spec.Description)
	}

	// Best-effort scan of locally cached tealdeer pages without overriding curated descriptions.
	for _, root := range tealdeerPageDirs(homeDir) {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			cmd := strings.TrimSuffix(e.Name(), ".md")
			if cmd == "" || hints[cmd] != "" {
				continue
			}
			if summary := readTLDRSummary(filepath.Join(root, e.Name())); summary != "" {
				hints[cmd] = cleanHint(summary)
			}
		}
	}

	keys := make([]string, 0, len(hints))
	for k := range hints {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s\t%s\n", k, hints[k])
	}

	dir := filepath.Join(homeDir, ".cache", "umbra")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, "cmd-hints.tsv")
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func tealdeerPageDirs(homeDir string) []string {
	bases := []string{
		filepath.Join(homeDir, ".cache", "tealdeer", "tldr-pages", "pages"),
		filepath.Join(homeDir, "Library", "Caches", "tealdeer", "tldr-pages", "pages"),
	}
	var out []string
	for _, base := range bases {
		for _, osDir := range []string{"common", "linux", "osx", "windows"} {
			out = append(out, filepath.Join(base, osDir))
		}
	}
	return out
}

func readTLDRSummary(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "> ") {
			s := strings.TrimSpace(strings.TrimPrefix(line, "> "))
			if strings.HasPrefix(strings.ToLower(s), "more information:") {
				continue
			}
			return strings.TrimSuffix(s, ".")
		}
	}
	return ""
}

func cleanHint(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}
