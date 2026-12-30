package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/brand"
	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/tokens"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

func runPrompt(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	sub := "list"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}

	switch sub {
	case "list":
		fs := flag.NewFlagSet("prompt list", flag.ContinueOnError)
		fs.SetOutput(stderr)
		jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
		manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
		homeDir := fs.String("home-dir", "", "override target home directory")
		stateDir := fs.String("state-dir", "", "override state directory")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		active := umbra.PromptEclipse
		if eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir}); err == nil {
			if m, ok, err := eng.LoadSetupManifest(); err == nil && ok && m.Prompt != "" {
				active = m.Prompt
			}
		}
		styles := []map[string]any{
			{"id": string(umbra.PromptEclipse), "description": "Heavy 2-line cockpit frame (┏━ / ┗━)", "active": active == umbra.PromptEclipse},
			{"id": string(umbra.PromptZen), "description": "Minimal frameless Pure-style prompt", "active": active == umbra.PromptZen},
			{"id": string(umbra.PromptCapsule), "description": "Modern Nerd Font rounded pills", "active": active == umbra.PromptCapsule},
			{"id": string(umbra.PromptOrbit), "description": "Single-line high-density with [work]/[personal] badge", "active": active == umbra.PromptOrbit},
		}
		if *jsonOut {
			return writeJSON(stdout, stderr, map[string]any{"active": active, "styles": styles})
		}
		for _, s := range styles {
			mark := "  "
			if s["active"].(bool) {
				mark = "* "
			}
			fmt.Fprintf(stdout, "%s%-8s  %s\n", mark, s["id"], s["description"])
		}
		return 0

	case "set":
		fs := flag.NewFlagSet("prompt set", flag.ContinueOnError)
		fs.SetOutput(stderr)
		jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
		manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
		homeDir := fs.String("home-dir", "", "override target home directory")
		stateDir := fs.String("state-dir", "", "override state directory")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		rem := fs.Args()
		if len(rem) == 0 {
			fmt.Fprintln(stderr, "umbra prompt set: name a style: eclipse, zen, capsule, or orbit")
			return 2
		}
		styleRaw := rem[0]
		if err := fs.Parse(rem[1:]); err != nil {
			return 2
		}
		style, err := umbra.ParsePromptStyle(styleRaw)
		if err != nil {
			fmt.Fprintf(stderr, "umbra prompt set: %v\n", err)
			return 2
		}
		return applyPromptOrTheme(style, "", *jsonOut, runtime.Options{
			ManifestDir: *manifestDir,
			HomeDir:     *homeDir,
			StateDir:    *stateDir,
		}, stdout, stderr, newEng, "umbra prompt set")

	default:
		fmt.Fprintf(stderr, "umbra prompt: unknown subcommand %q (list or set <style>)\n", sub)
		return 2
	}
}

// applyPromptOrTheme updates manifest.json with the new prompt style and/or theme variant and
// immediately redeploys the active Starship/theme configs without re-running the full wizard.
func applyPromptOrTheme(prompt umbra.PromptStyle, theme umbra.ThemeVariant, jsonOut bool, opts runtime.Options, stdout, stderr io.Writer, newEng engineFactory, cmdName string) int {
	eng, err := newEng(opts)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
		return 1
	}
	env, err := eng.Detect()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
		return 1
	}
	m, ok, err := eng.LoadSetupManifest()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
		return 1
	}
	if !ok {
		m = umbra.SetupManifest{
			Version: umbra.SetupManifestVersion,
			Theme:   umbra.ThemeUmbra,
			Prompt:  umbra.PromptEclipse,
			Profile: umbra.ProfileDefault,
			Shell:   umbra.SetupShell{Name: umbra.ShellFish},
		}
	}
	if prompt != "" {
		m.Prompt = prompt
	}
	if m.Prompt == "" {
		m.Prompt = umbra.PromptEclipse
	}
	if theme != "" {
		m.Theme = theme
	}
	if m.Theme == "" {
		m.Theme = umbra.ThemeUmbra
	}
	if err := eng.SaveSetupManifest(m); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
		return 1
	}

	deployedViaApply := false
	if st, err := eng.Mode(); err == nil && st.Mode != "" {
		_, aerr := eng.Apply(umbra.Selection{
			Mode:      st.Mode,
			Theme:     m.Theme,
			Prompt:    m.Prompt,
			SkipTools: true,
		}, umbra.ApplyOptions{
			Force:        true,
			SkipPackages: true,
			SkipTools:    true,
		}, nil)
		if aerr == nil {
			deployedViaApply = true
		} else if prompt != "" && theme == "" {
			fmt.Fprintf(stderr, "%s: %v\n", cmdName, aerr)
			return 1
		}
	}

	dest := deploy.ExpandPath("~/.config/starship.toml", env.HomeDir, "", "", "")
	if !deployedViaApply {
		customPath := filepath.Join(env.ConfigDir, "starship.toml")
		var content string
		if raw, rerr := os.ReadFile(customPath); rerr == nil {
			content = string(raw)
		} else {
			tm, perr := tokens.Parse(brand.TokensJSON)
			if perr != nil {
				fmt.Fprintf(stderr, "%s: %v\n", cmdName, perr)
				return 1
			}
			content = tokens.RenderStarshipStyle(tm, string(m.Theme), string(m.Prompt))
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
			return 1
		}
		if err := os.WriteFile(dest, []byte(content), 0o644); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
			return 1
		}
	}

	if jsonOut {
		return writeJSON(stdout, stderr, map[string]any{
			"theme":     m.Theme,
			"prompt":    m.Prompt,
			"starship":  dest,
			"applied":   deployedViaApply,
		})
	}
	fmt.Fprintf(stdout, "Set theme=%s prompt=%s (%s)\n", m.Theme, m.Prompt, dest)
	return 0
}
