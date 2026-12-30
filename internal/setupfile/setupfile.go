// Package setupfile reads and writes the setup manifest, ~/.config/umbra/manifest.json
// (setup v2, D14): what a person chose for `umbra setup`. It never holds the Mode or a secret.
package setupfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// DefaultPath is where `umbra setup` looks for the manifest: <ConfigDir>/manifest.json.
func DefaultPath(env umbra.Environment) string {
	return filepath.Join(env.ConfigDir, "manifest.json")
}

// Load reads a manifest strictly: an unknown field, trailing data, a missing or newer version,
// and an invalid profile or theme are errors that name the file.
func Load(path string) (umbra.SetupManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return umbra.SetupManifest{}, err
	}
	// The version first, leniently: a newer manifest carries fields this umbra does not know,
	// and what to tell its owner is to update umbra.
	var v struct{ Version int }
	if err := json.Unmarshal(raw, &v); err == nil && v.Version > umbra.SetupManifestVersion {
		return umbra.SetupManifest{}, fmt.Errorf("%s: manifest version %d is newer than this umbra understands (%d)", path, v.Version, umbra.SetupManifestVersion)
	}
	var m umbra.SetupManifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return m, fmt.Errorf("%s: unexpected data after the manifest", path)
	}
	switch m.Version {
	case 1, 2: // v1 had no shell; v1/v2 had no prompt: default to fish / eclipse
		m.Version = umbra.SetupManifestVersion
	case umbra.SetupManifestVersion:
	default:
		return m, fmt.Errorf("%s: manifest version %d is not valid: want \"version\": %d", path, m.Version, umbra.SetupManifestVersion)
	}
	if m.Profile, err = umbra.ParseProfile(string(m.Profile)); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if m.Theme, err = umbra.ParseThemeVariant(string(m.Theme)); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if m.Prompt, err = umbra.ParsePromptStyle(string(m.Prompt)); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	if m.Shell.Name == "" {
		m.Shell.Name = umbra.ShellFish
	}
	if err := Validate(m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

var userName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// ValidUserName checks the user stage's name rule; the error names the field.
func ValidUserName(name string) error {
	if name == "root" || strings.HasSuffix(name, "-") || !userName.MatchString(name) {
		return fmt.Errorf("user.name %q: must match %s, not end in a hyphen and not be root", name, userName)
	}
	return nil
}

// MDAgents are the agents an md_sources entry can target.
var MDAgents = []string{"claude", "opencode"}

// Validate checks the setup-v2 fields; each error names its field.
func Validate(m umbra.SetupManifest) error {
	if m.User != nil {
		if err := ValidUserName(m.User.Name); err != nil {
			return err
		}
	}
	if _, err := umbra.ParsePromptStyle(string(m.Prompt)); err != nil {
		return err
	}
	if !slices.Contains([]umbra.ShellName{umbra.ShellFish, umbra.ShellZsh, umbra.ShellBash}, m.Shell.Name) {
		return fmt.Errorf("shell.name %q: must be fish, zsh or bash", m.Shell.Name)
	}
	for i, s := range m.AI.MDSources {
		if s.Source == "" {
			return fmt.Errorf("ai.md_sources[%d].source: is empty", i)
		}
		if !slices.Contains(MDAgents, s.Agent) {
			return fmt.Errorf("ai.md_sources[%d].agent %q: must be one of %v", i, s.Agent, MDAgents)
		}
	}
	return nil
}

// Save writes a manifest atomically (a temp file, then a rename), mode 0644, creating its
// directory.
func Save(path string, m umbra.SetupManifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
