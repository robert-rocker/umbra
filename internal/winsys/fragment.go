package winsys

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/robert-rocker/umbra/brand"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/internal/tokens"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

var (
	// Windows.Terminal.Wsl dynamic profile generator UUIDv5 namespace.
	wslDynamicNamespace = [16]byte{0x2b, 0xde, 0x4a, 0x90, 0xd0, 0x5f, 0x40, 0x1c, 0x94, 0x92, 0xe4, 0x08, 0x84, 0xea, 0xd1, 0xd8}
	// Windows.Terminal.Fragments namespace for external fragment profile IDs.
	fragmentRootNamespace = [16]byte{0xf6, 0x5d, 0xdb, 0x7e, 0x70, 0x6b, 0x44, 0x99, 0x8a, 0x50, 0x40, 0x31, 0x3c, 0xaf, 0x51, 0x0a}
	safeFragRe            = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func utf16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(out[2*i:], c)
	}
	return out
}

func uuidV5Bytes(ns [16]byte, name []byte) [16]byte {
	h := sha1.New()
	h.Write(ns[:])
	h.Write(name)
	sum := h.Sum(nil)
	var out [16]byte
	copy(out[:], sum[:16])
	out[6] = (out[6] & 0x0f) | 0x50 // version 5
	out[8] = (out[8] & 0x3f) | 0x80 // RFC 4122 variant
	return out
}

func formatGUID(b [16]byte) string {
	return fmt.Sprintf("{%08x-%04x-%04x-%04x-%012x}",
		binary.BigEndian.Uint32(b[0:4]),
		binary.BigEndian.Uint16(b[4:6]),
		binary.BigEndian.Uint16(b[6:8]),
		binary.BigEndian.Uint16(b[8:10]),
		b[10:16])
}

func normalizeGUID(g string) string {
	g = strings.ToLower(strings.TrimSpace(g))
	if g == "" {
		return ""
	}
	if !strings.HasPrefix(g, "{") {
		g = "{" + g
	}
	if !strings.HasSuffix(g, "}") {
		g += "}"
	}
	return g
}

// WSLProfileGUID returns the deterministic GUID Windows Terminal's built-in
// Windows.Terminal.Wsl dynamic profile generator assigns to distro.
func WSLProfileGUID(distro string) string {
	return formatGUID(uuidV5Bytes(wslDynamicNamespace, utf16LE(distro)))
}

// MicrosoftWSLFragmentGUID returns the deterministic GUID Windows Terminal computes
// for an entry in Fragments\Microsoft.WSL when the fragment omits an explicit guid.
func MicrosoftWSLFragmentGUID(distro string) string {
	appNS := uuidV5Bytes(fragmentRootNamespace, utf16LE("Microsoft.WSL"))
	return formatGUID(uuidV5Bytes(appNS, utf16LE(distro)))
}

// DiscoverWSLProfileGUIDs collects profile GUIDs for distro from Microsoft.WSL fragments,
// Windows Terminal settings.json, and deterministic UUIDv5 fallbacks (deduplicated, ordered).
func DiscoverWSLProfileGUIDs(localAppData, programData, distro string) []string {
	var out []string
	add := func(g string) {
		g = normalizeGUID(g)
		if g != "" && !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	foundFragment := false
	for _, base := range []string{localAppData, programData} {
		if strings.TrimSpace(base) == "" {
			continue
		}
		dir := winJoin(base, "Microsoft", "Windows Terminal", "Fragments", "Microsoft.WSL")
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
				continue
			}
			raw, err := os.ReadFile(winJoin(dir, e.Name()))
			if err != nil {
				continue
			}
			var doc struct {
				Profiles []struct {
					GUID string `json:"guid"`
					Name string `json:"name"`
				} `json:"profiles"`
			}
			if json.Unmarshal(stripJSONC(raw), &doc) != nil {
				continue
			}
			for _, p := range doc.Profiles {
				if strings.EqualFold(p.Name, distro) {
					foundFragment = true
					if p.GUID != "" {
						add(p.GUID)
					} else {
						add(MicrosoftWSLFragmentGUID(p.Name))
					}
				}
			}
		}
	}
	if strings.TrimSpace(localAppData) != "" {
		for _, rel := range settingsRel {
			raw, err := os.ReadFile(winJoin(localAppData, rel...))
			if err != nil {
				continue
			}
			var doc struct {
				Profiles struct {
					List []struct {
						GUID string `json:"guid"`
						Name string `json:"name"`
					} `json:"list"`
				} `json:"profiles"`
			}
			if json.Unmarshal(stripJSONC(raw), &doc) != nil {
				continue
			}
			for _, p := range doc.Profiles.List {
				if strings.EqualFold(p.Name, distro) && !strings.HasPrefix(p.Name, "Umbra ") && p.GUID != "" {
					add(p.GUID)
				}
			}
		}
	}
	add(WSLProfileGUID(distro))
	if !foundFragment {
		add(MicrosoftWSLFragmentGUID(distro))
	}
	return out
}

type fragmentFont struct {
	Face string `json:"face"`
}

type fragmentProfile struct {
	Updates     string       `json:"updates,omitempty"`
	Name        string       `json:"name,omitempty"`
	Commandline string       `json:"commandline"`
	ColorScheme string       `json:"colorScheme"`
	Font        fragmentFont `json:"font"`
}

type fragmentDoc struct {
	Profiles []fragmentProfile `json:"profiles"`
	Schemes  []json.RawMessage `json:"schemes"`
}

// Fragment builds the Windows Terminal JSON fragment: the three Umbra schemes (from the
// generated tokens) and profile updates for distro using the variant's scheme and face.
func Fragment(distro string, variant umbra.ThemeVariant, face string) ([]byte, error) {
	return FragmentWithGUIDs(distro, "", variant, face, nil)
}

// FragmentWithUser builds the Windows Terminal JSON fragment, pinning -u <user> in the WSL
// command line when user is non-empty so the profile does not depend on /etc/wsl.conf booting.
func FragmentWithUser(distro, user string, variant umbra.ThemeVariant, face string) ([]byte, error) {
	return FragmentWithGUIDs(distro, user, variant, face, nil)
}

// FragmentWithGUIDs builds a fragment that updates existing WSL profile GUIDs in place
// (omitting "name" so no duplicate profile is created and the distro icon is preserved).
// For "powershell", it emits a standalone "Umbra · PowerShell 7" profile.
func FragmentWithGUIDs(distro, user string, variant umbra.ThemeVariant, face string, guids []string) ([]byte, error) {
	return fragment(distro, user, variant, face, guids, PowerShellCommandline(ScriptPolicy{}))
}

// PowerShellFragment builds the "Umbra · PowerShell 7" fragment for a host with policy.
func PowerShellFragment(variant umbra.ThemeVariant, face string, policy ScriptPolicy) ([]byte, error) {
	return fragment("powershell", "", variant, face, nil, PowerShellCommandline(policy))
}

func fragment(distro, user string, variant umbra.ThemeVariant, face string, guids []string, pwsh string) ([]byte, error) {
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
	if distro == "powershell" {
		doc.Profiles = []fragmentProfile{{
			Name:        "Umbra · PowerShell 7",
			Commandline: pwsh,
			ColorScheme: scheme,
			Font:        fragmentFont{Face: face},
		}}
	} else {
		if strings.ContainsAny(distro, `'"`) {
			return nil, fmt.Errorf("distro name %q cannot hold a quote (' or \")", distro)
		}
		cmd := "wsl.exe -d " + distro + " --cd ~"
		if user != "" {
			if err := sysuser.CheckName(user); err != nil {
				return nil, err
			}
			cmd = "wsl.exe -d " + distro + " -u " + user + " --cd ~"
		}
		if len(guids) == 0 {
			guids = []string{WSLProfileGUID(distro), MicrosoftWSLFragmentGUID(distro)}
		}
		seen := map[string]bool{}
		for _, g := range guids {
			ng := normalizeGUID(g)
			if ng == "" || seen[ng] {
				continue
			}
			seen[ng] = true
			doc.Profiles = append(doc.Profiles, fragmentProfile{
				Updates:     ng,
				Commandline: cmd,
				ColorScheme: scheme,
				Font:        fragmentFont{Face: face},
			})
		}
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func distroFragmentFile(distro string) string {
	if distro == "powershell" {
		return "umbra-powershell.json"
	}
	safe := strings.Trim(safeFragRe.ReplaceAllString(strings.ToLower(distro), "-"), "-")
	if safe == "" {
		safe = "wsl"
	}
	return "umbra-" + safe + ".json"
}

// UpdateFragmentUser rewrites the matching distro profile's commandline in both the per-distro
// fragment and legacy umbra.json (if present) to `wsl.exe -d <distro> -u <user> --cd ~`.
func UpdateFragmentUser(localAppData, distro, user string) error {
	if err := sysuser.CheckName(user); err != nil {
		return err
	}
	if strings.ContainsAny(distro, `'"`) {
		return fmt.Errorf("distro name %q cannot hold a quote (' or \")", distro)
	}
	dir := fragmentDir(localAppData)
	targets := []string{winJoin(dir, distroFragmentFile(distro)), winJoin(dir, "umbra.json")}
	prefix := "wsl.exe -d " + distro + " "
	wantCmd := "wsl.exe -d " + distro + " -u " + user + " --cd ~"
	for _, p := range targets {
		raw, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read fragment: %w", err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("parse fragment: %w", err)
		}
		profiles, _ := doc["profiles"].([]any)
		changed := false
		for _, entry := range profiles {
			prof, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			cmd, _ := prof["commandline"].(string)
			if strings.HasPrefix(cmd, prefix) && cmd != wantCmd {
				prof["commandline"] = wantCmd
				changed = true
			}
		}
		if !changed {
			continue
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
	}
	return nil
}

func fragmentDir(localAppData string) string {
	return winJoin(localAppData, "Microsoft", "Windows Terminal", "Fragments", "Umbra")
}

// WriteFragment writes the legacy fragment path umbra.json under %LOCALAPPDATA%.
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

// WriteDistroFragment writes a per-distro fragment (umbra-<distro>.json) under %LOCALAPPDATA%
// and prunes any stale standalone duplicate profile for distro from legacy umbra.json.
func WriteDistroFragment(localAppData, distro string, data []byte) (string, error) {
	dir := fragmentDir(localAppData)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create fragment folder: %w", err)
	}
	p := winJoin(dir, distroFragmentFile(distro))
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return "", fmt.Errorf("write fragment: %w", err)
	}
	if distro != "powershell" {
		_ = pruneLegacyDuplicateProfile(localAppData, distro)
	}
	return p, nil
}

// pruneLegacyDuplicateProfile removes any standalone "Umbra - <distro>" / "Umbra · <distro>"
// entry without "updates" from legacy Fragments\Umbra\umbra.json, deleting the file if empty.
func pruneLegacyDuplicateProfile(localAppData, distro string) error {
	p := winJoin(fragmentDir(localAppData), "umbra.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	profiles, _ := doc["profiles"].([]any)
	kept := make([]any, 0, len(profiles))
	prefix := "wsl.exe -d " + distro + " "
	removed := false
	for _, entry := range profiles {
		prof, ok := entry.(map[string]any)
		if !ok {
			kept = append(kept, entry)
			continue
		}
		name, _ := prof["name"].(string)
		updates, _ := prof["updates"].(string)
		cmd, _ := prof["commandline"].(string)
		isDup := updates == "" && (name == "Umbra - "+distro || name == "Umbra · "+distro || (name != "" && strings.HasPrefix(cmd, prefix)))
		if isDup {
			removed = true
			continue
		}
		kept = append(kept, entry)
	}
	if !removed {
		return nil
	}
	if len(kept) == 0 {
		return os.Remove(p)
	}
	doc["profiles"] = kept
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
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
