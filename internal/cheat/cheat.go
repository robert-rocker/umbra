// Package cheat loads, indexes, fuzzy-searches, and looks up Umbra's offline-first
// Spotlight cheatsheet entries (ADR 0070).
//
// It never makes network calls unless Lookup is invoked with online=true.
package cheat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// DefaultCheatShURL is the opt-in online lookup endpoint (only queried when online=true).
const DefaultCheatShURL = "https://cheat.sh"

// Load builds the offline cheatsheet index by merging curated cheats.json entries,
// catalog mise tools, user custom markdown under ~/.config/umbra/cheats/*.md, and
// locally cached tealdeer pages.
func Load(cheatsJSON []byte, tools []domain.ToolSpec, homeDir string) ([]umbra.CheatEntry, error) {
	var out []umbra.CheatEntry
	seenCmd := map[string]bool{}

	if len(cheatsJSON) > 0 {
		var doc struct {
			Entries []umbra.CheatEntry `json:"entries"`
		}
		if err := json.Unmarshal(cheatsJSON, &doc); err != nil {
			return nil, fmt.Errorf("parse cheats.json: %w", err)
		}
		for _, e := range doc.Entries {
			if e.Source == "" {
				e.Source = "umbra"
			}
			out = append(out, e)
			if key := strings.ToLower(strings.TrimSpace(e.Title)); key != "" {
				seenCmd[key] = true
			}
			if key := strings.ToLower(strings.TrimSpace(e.Command)); key != "" {
				seenCmd[key] = true
			}
		}
	}

	for _, t := range tools {
		cmd := strings.TrimSpace(t.Command)
		if cmd == "" {
			cmd = t.ID
		}
		if seenCmd[strings.ToLower(cmd)] || seenCmd[strings.ToLower(t.ID)] {
			continue
		}
		body := fmt.Sprintf("Installed via mise: `%s`", t.MisePkg)
		if t.Component != "" {
			body += fmt.Sprintf("\nComponent: %s", t.Component)
		}
		if !t.WorkSafe {
			body += "\nPolicy: personal Mode only"
		}
		out = append(out, umbra.CheatEntry{
			ID:       "tool-" + t.ID,
			Title:    cmd,
			Category: umbra.CheatTools,
			Summary:  t.Description,
			Command:  cmd,
			Body:     body,
			Tags:     []string{t.ID, t.Component, "mise"},
			Source:   "catalog",
		})
		seenCmd[strings.ToLower(cmd)] = true
	}

	if homeDir != "" {
		out = append(out, loadCustomMarkdown(filepath.Join(homeDir, ".config", "umbra", "cheats"))...)
		out = append(out, loadTealdeerPages(homeDir)...)
	}

	return out, nil
}

func loadCustomMarkdown(dir string) []umbra.CheatEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []umbra.CheatEntry
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			continue
		}
		base := strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
		out = append(out, parseCustomMarkdown(base, de.Name(), string(raw))...)
	}
	return out
}

func parseCustomMarkdown(slug, filename, content string) []umbra.CheatEntry {
	var out []umbra.CheatEntry
	var heading, summary, firstCmd string
	var bodyLines []string
	inFence := false
	idx := 0

	flush := func() {
		if heading == "" {
			return
		}
		idx++
		cmd := strings.TrimSpace(firstCmd)
		if cmd == "" {
			cmd = heading
		}
		sum := strings.TrimSpace(summary)
		if sum == "" {
			for _, ln := range bodyLines {
				t := strings.TrimSpace(ln)
				if t != "" && !strings.HasPrefix(t, "```") {
					sum = t
					break
				}
			}
		}
		out = append(out, umbra.CheatEntry{
			ID:       fmt.Sprintf("custom-%s-%d", slug, idx),
			Title:    heading,
			Category: umbra.CheatCustom,
			Summary:  sum,
			Command:  cmd,
			Body:     strings.TrimSpace(strings.Join(bodyLines, "\n")),
			Tags:     []string{"custom", slug},
			Source:   filename,
		})
	}

	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			bodyLines = append(bodyLines, line)
			continue
		}
		if !inFence && strings.HasPrefix(line, "## ") {
			flush()
			heading = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			summary = ""
			firstCmd = ""
			bodyLines = nil
			continue
		}
		if heading == "" {
			continue
		}
		if summary == "" && !inFence && strings.HasPrefix(trimmed, "> ") {
			summary = strings.TrimSpace(strings.TrimPrefix(trimmed, "> "))
			continue
		}
		if inFence && firstCmd == "" && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			firstCmd = trimmed
		} else if !inFence && firstCmd == "" && strings.HasPrefix(trimmed, "`") && strings.HasSuffix(trimmed, "`") && len(trimmed) > 2 {
			firstCmd = strings.Trim(trimmed, "`")
		}
		bodyLines = append(bodyLines, line)
	}
	flush()
	return out
}

func loadTealdeerPages(homeDir string) []umbra.CheatEntry {
	bases := []string{
		filepath.Join(homeDir, ".cache", "tealdeer", "tldr-pages", "pages"),
		filepath.Join(homeDir, "Library", "Caches", "tealdeer", "tldr-pages", "pages"),
	}
	seen := map[string]bool{}
	var out []umbra.CheatEntry
	for _, base := range bases {
		for _, osDir := range []string{"common", "linux", "osx", "windows"} {
			dir := filepath.Join(base, osDir)
			files, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
					continue
				}
				name := strings.TrimSuffix(f.Name(), ".md")
				if seen[name] {
					continue
				}
				raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
				if err != nil {
					continue
				}
				if entry, ok := parseTLDRPage(name, osDir, string(raw)); ok {
					out = append(out, entry)
					seen[name] = true
				}
			}
		}
	}
	return out
}

func parseTLDRPage(name, osDir, content string) (umbra.CheatEntry, bool) {
	var summary, firstCmd string
	var bodyLines []string
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "# "):
			continue
		case strings.HasPrefix(trimmed, "> "):
			s := strings.TrimSpace(strings.TrimPrefix(trimmed, "> "))
			if strings.HasPrefix(strings.ToLower(s), "more information:") {
				continue
			}
			if summary == "" {
				summary = strings.TrimSuffix(s, ".")
			}
		case strings.HasPrefix(trimmed, "- "):
			bodyLines = append(bodyLines, trimmed)
		case strings.HasPrefix(trimmed, "`") && strings.HasSuffix(trimmed, "`") && len(trimmed) > 2:
			cmd := strings.Trim(trimmed, "`")
			if firstCmd == "" {
				firstCmd = cmd
			}
			bodyLines = append(bodyLines, "  "+cmd)
		}
	}
	if summary == "" && len(bodyLines) == 0 {
		return umbra.CheatEntry{}, false
	}
	return umbra.CheatEntry{
		ID:       "tldr-" + name,
		Title:    name,
		Category: umbra.CheatTLDR,
		Summary:  summary,
		Command:  firstCmd,
		Body:     strings.Join(bodyLines, "\n"),
		Tags:     []string{"tldr", osDir, name},
		Source:   "tldr/" + osDir,
	}, true
}

// Search filters entries by category and ranks them by fuzzy/prefix/substring match quality.
func Search(entries []umbra.CheatEntry, query string, cat umbra.CheatCategory) []umbra.CheatEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	if cat == "" {
		cat = umbra.CheatAll
	}
	type scored struct {
		entry umbra.CheatEntry
		score int
		idx   int
	}
	var matches []scored
	for i, e := range entries {
		if cat != umbra.CheatAll && e.Category != cat {
			continue
		}
		if q == "" {
			matches = append(matches, scored{entry: e, score: 1, idx: i})
			continue
		}
		if s := scoreEntry(e, q); s > 0 {
			matches = append(matches, scored{entry: e, score: s, idx: i})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].idx < matches[j].idx
	})
	out := make([]umbra.CheatEntry, len(matches))
	for i, m := range matches {
		out[i] = m.entry
	}
	return out
}

func scoreEntry(e umbra.CheatEntry, q string) int {
	title := strings.ToLower(e.Title)
	cmd := strings.ToLower(e.Command)
	sum := strings.ToLower(e.Summary)
	body := strings.ToLower(e.Body)
	tags := strings.ToLower(strings.Join(e.Tags, " "))

	score := 0
	switch {
	case title == q || cmd == q:
		score = 1000
	case strings.HasPrefix(title, q) || strings.HasPrefix(cmd, q):
		score = 800
	case hasWordPrefix(title, q) || hasWordPrefix(cmd, q):
		score = 650
	case strings.Contains(title, q) || strings.Contains(cmd, q):
		score = 500
	case strings.Contains(tags, q):
		score = 400
	case strings.Contains(sum, q):
		score = 300
	case strings.Contains(body, q):
		score = 150
	case isSubsequence(q, title) || isSubsequence(q, cmd):
		score = 100
	}
	if score > 0 && e.Category != umbra.CheatTLDR {
		// Slight preference for curated Umbra/tool/key/custom entries over raw tldr pages on ties.
		score += 20
	}
	if score > 0 {
		// Prefer shorter, tighter title matches.
		score -= min(len(title), 19)
	}
	return score
}

func hasWordPrefix(text, q string) bool {
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '/' || r == ':'
	}) {
		if strings.HasPrefix(tok, q) {
			return true
		}
	}
	return false
}

func isSubsequence(needle, haystack string) bool {
	if needle == "" {
		return true
	}
	ni := 0
	for i := 0; i < len(haystack) && ni < len(needle); i++ {
		if haystack[i] == needle[ni] {
			ni++
		}
	}
	return ni == len(needle)
}

// Lookup resolves a single cheatsheet query offline by default. It ONLY queries cheat.sh
// over HTTP when online is explicitly true.
func Lookup(ctx context.Context, entries []umbra.CheatEntry, query string, online bool, runner providers.Runner, client *http.Client, baseURL string) (umbra.CheatEntry, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return umbra.CheatEntry{}, errors.New("cheat lookup: empty query")
	}
	if !online {
		matches := Search(entries, q, umbra.CheatAll)
		if len(matches) > 0 {
			return matches[0], nil
		}
		if runner != nil && runner.LookPath("tldr") {
			if out, err := runner.Run(ctx, "tldr", "--offline", q); err == nil && strings.TrimSpace(out) != "" {
				return umbra.CheatEntry{
					ID:       "tldr-cli-" + q,
					Title:    q,
					Category: umbra.CheatTLDR,
					Summary:  "Offline tealdeer page",
					Command:  q,
					Body:     strings.TrimSpace(out),
					Source:   "tldr --offline",
				}, nil
			}
		}
		return umbra.CheatEntry{}, fmt.Errorf("no offline cheatsheet entry for %q (press Ctrl+O or pass --online to query cheat.sh)", q)
	}

	if baseURL == "" {
		baseURL = DefaultCheatShURL
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/" + url.PathEscape(q) + "?T"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return umbra.CheatEntry{}, err
	}
	req.Header.Set("User-Agent", "curl/umbra")
	resp, err := client.Do(req)
	if err != nil {
		return umbra.CheatEntry{}, fmt.Errorf("cheat.sh lookup %q: %w", q, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return umbra.CheatEntry{}, fmt.Errorf("cheat.sh lookup %q: %s", q, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return umbra.CheatEntry{}, fmt.Errorf("read cheat.sh response: %w", err)
	}
	return umbra.CheatEntry{
		ID:       "online-" + q,
		Title:    q,
		Category: umbra.CheatOnline,
		Summary:  "Live result from cheat.sh",
		Command:  q,
		Body:     strings.TrimSpace(string(body)),
		Source:   "cheat.sh",
	}, nil
}
