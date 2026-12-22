package winsys

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/robert-rocker/umbra/brand"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/internal/tokens"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

type fragmentFont struct {
	Face string `json:"face"`
}

type fragmentProfile struct {
	Name        string       `json:"name"`
	Commandline string       `json:"commandline"`
	ColorScheme string       `json:"colorScheme"`
	Font        fragmentFont `json:"font"`
}

type fragmentDoc struct {
	Profiles []fragmentProfile `json:"profiles"`
	Schemes  []json.RawMessage `json:"schemes"`
}

// Fragment builds the Windows Terminal JSON fragment: the three Umbra schemes (from the
// generated tokens) and one profile for distro that uses the variant's scheme and face.
func Fragment(distro string, variant umbra.ThemeVariant, face string) ([]byte, error) {
	return FragmentWithUser(distro, "", variant, face)
}

// FragmentWithUser builds the Windows Terminal JSON fragment, pinning -u <user> in the WSL
// command line when user is non-empty so the profile does not depend on /etc/wsl.conf booting.
func FragmentWithUser(distro, user string, variant umbra.ThemeVariant, face string) ([]byte, error) {
	tm, err := tokens.Parse(brand.TokensJSON)
	if err != nil {
		return nil, err
	}
	doc := fragmentDoc{}
	scheme := ""
	for _, v := range tm.OrderedVariants() {
		raw := tokens.RenderWindowsTerminal(v)
		var head struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(raw), &head); err != nil {
			return nil, fmt.Errorf("scheme %s: %w", v.Key, err)
		}
		doc.Schemes = append(doc.Schemes, json.RawMessage(raw))
		if v.Key == string(variant) {
			scheme = head.Name
		}
	}
	if scheme == "" {
		return nil, fmt.Errorf("unknown theme variant %q", variant)
	}
	profileName := "Umbra · " + distro
	var cmd string
	if distro == "powershell" {
		profileName = "Umbra · PowerShell 7"
		cmd = "pwsh.exe -NoLogo"
	} else {
		if strings.ContainsAny(distro, `'"`) {
			return nil, fmt.Errorf("distro name %q cannot hold a quote (' or \")", distro)
		}
		if user != "" {
			if err := sysuser.CheckName(user); err != nil {
				return nil, err
			}
			cmd = "wsl.exe -d " + distro + " -u " + user + " --cd ~"
		} else {
			cmd = "wsl.exe -d " + distro + " --cd ~"
		}
	}
	doc.Profiles = []fragmentProfile{{
		Name:        profileName,
		Commandline: cmd,
		ColorScheme: scheme,
		Font:        fragmentFont{Face: face},
	}}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// UpdateFragmentUser rewrites the matching distro profile's commandline in umbra.json to
// `wsl.exe -d <distro> -u <user> --cd ~`, preserving all other fields and schemes.
// It is a no-op when umbra.json does not exist.
func UpdateFragmentUser(localAppData, distro, user string) error {
	if err := sysuser.CheckName(user); err != nil {
		return err
	}
	if strings.ContainsAny(distro, `'"`) {
		return fmt.Errorf("distro name %q cannot hold a quote (' or \")", distro)
	}
	p := winJoin(fragmentDir(localAppData), "umbra.json")
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read fragment: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse fragment: %w", err)
	}
	profiles, _ := doc["profiles"].([]any)
	prefix := "wsl.exe -d " + distro + " "
	wantCmd := "wsl.exe -d " + distro + " -u " + user + " --cd ~"
	changed := false
	for _, entry := range profiles {
		prof, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		cmd, _ := prof["commandline"].(string)
		if strings.HasPrefix(cmd, prefix) {
			if cmd != wantCmd {
				prof["commandline"] = wantCmd
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode fragment: %w", err)
	}
	b = append(b, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("write fragment: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit fragment: %w", err)
	}
	return nil
}

func fragmentDir(localAppData string) string {
	return winJoin(localAppData, "Microsoft", "Windows Terminal", "Fragments", "Umbra")
}

// WriteFragment writes the fragment under %LOCALAPPDATA% and returns its path.
func WriteFragment(localAppData string, data []byte) (string, error) {
	dir := fragmentDir(localAppData)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create fragment folder: %w", err)
	}
	p := winJoin(dir, "umbra.json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return "", fmt.Errorf("write fragment: %w", err)
	}
	return p, nil
}

// RemoveFragment removes Umbra's fragment folder; a missing one is not an error.
func RemoveFragment(localAppData string) error {
	if err := os.RemoveAll(fragmentDir(localAppData)); err != nil {
		return fmt.Errorf("remove fragment folder: %w", err)
	}
	return nil
}

var settingsRel = [][]string{
	{"Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json"},
	{"Packages", "Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe", "LocalState", "settings.json"},
	{"Microsoft", "Windows Terminal", "settings.json"},
}

// DefaultsHint reads (never writes) each Windows Terminal settings.json and returns one
// line for each of colorScheme and font that profiles.defaults sets, because those outrank
// the fragment's profile (ADR 0043). Unreadable or unparsable files give no line.
func DefaultsHint(localAppData string) []string {
	var lines []string
	for _, rel := range settingsRel {
		p := winJoin(localAppData, rel...)
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s struct {
			Profiles struct {
				Defaults struct {
					ColorScheme json.RawMessage `json:"colorScheme"`
					Font        struct {
						Face string `json:"face"`
					} `json:"font"`
					FontFace string `json:"fontFace"`
				} `json:"defaults"`
			} `json:"profiles"`
		}
		if err := json.Unmarshal(stripJSONC(raw), &s); err != nil {
			continue
		}
		d := s.Profiles.Defaults
		if cs := schemeName(d.ColorScheme); cs != "" {
			lines = append(lines, fmt.Sprintf("%s sets the color scheme %q for every profile; pick \"Umbra\" for the Umbra profile in Settings > Profiles > Umbra > Appearance.", p, cs))
		}
		face := d.Font.Face
		if face == "" {
			face = d.FontFace
		}
		if face != "" {
			lines = append(lines, fmt.Sprintf("%s sets the font %q for every profile; pick the Umbra font for the Umbra profile in Settings > Profiles > Umbra > Appearance.", p, face))
		}
	}
	return lines
}

// schemeName accepts "name" or {"light": "a", "dark": "b"}.
func schemeName(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var m struct{ Light, Dark string }
	if json.Unmarshal(raw, &m) == nil {
		switch {
		case m.Dark != "" && m.Light != "" && m.Dark != m.Light:
			return m.Dark + " / " + m.Light
		case m.Dark != "":
			return m.Dark
		default:
			return m.Light
		}
	}
	return ""
}

var trailingComma = regexp.MustCompile(`,(\s*[}\]])`)

// stripJSONC removes // and /* */ comments (outside strings) and trailing commas.
func stripJSONC(in []byte) []byte {
	var b strings.Builder
	s := string(in)
	s = strings.TrimPrefix(s, "\ufeff")
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				j = len(s) - 1
			}
			b.WriteString(s[i : j+1])
			i = j
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = len(s)
			} else {
				i += end + 3
			}
		default:
			b.WriteByte(c)
		}
	}
	return []byte(trailingComma.ReplaceAllString(b.String(), "$1"))
}
