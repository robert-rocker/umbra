package winsys

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
)

const (
	// NerdFace is the brand font face; FallbackFace is used when it cannot be installed.
	NerdFace     = "JetBrainsMono Nerd Font"
	FallbackFace = "Cascadia Mono"

	fontsRegKey = `HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts`
)

// FontPin is manifests/windows-font.json: the pinned release zip and the files to install.
type FontPin struct {
	URL    string   `json:"url"`
	SHA256 string   `json:"sha256"`
	Files  []string `json:"files"`
}

// FontResult says which face the terminal profile should use and why.
type FontResult struct {
	Face      string
	Installed bool
	Reason    string
}

// LoadFontPin reads windows-font.json from the manifests filesystem.
func LoadFontPin(fsys fs.FS) (FontPin, error) {
	b, err := fs.ReadFile(fsys, "windows-font.json")
	if err != nil {
		return FontPin{}, fmt.Errorf("read windows-font.json: %w", err)
	}
	var p FontPin
	if err := json.Unmarshal(b, &p); err != nil {
		return FontPin{}, fmt.Errorf("parse windows-font.json: %w", err)
	}
	return p, nil
}

func fallback(reason string) FontResult {
	return FontResult{Face: FallbackFace, Reason: reason}
}

// InstallFont installs the pinned Nerd Font for the current user: no admin needed. It
// verifies the SHA-256 before it writes anything, and falls back to Cascadia Mono, with a
// reason, on any failure.
func InstallFont(ctx context.Context, r providers.Runner, get func(url string) ([]byte, error), localAppData string, pin FontPin) FontResult {
	if pin.SHA256 == "" {
		return fallback("the font is not pinned yet")
	}
	if len(pin.Files) == 0 {
		return fallback("the font pin lists no files")
	}
	data, err := get(pin.URL)
	if err != nil {
		return fallback("the font download failed: " + err.Error())
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), pin.SHA256) {
		return fallback("the font download does not match its pinned checksum")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fallback("the font archive is not a zip: " + err.Error())
	}
	contents := make(map[string][]byte, len(pin.Files))
	for _, want := range pin.Files {
		b, err := readZipFile(zr, want)
		if err != nil {
			return fallback(err.Error())
		}
		contents[want] = b
	}
	dir := winJoin(localAppData, "Microsoft", "Windows", "Fonts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fallback("the fonts folder could not be created: " + err.Error())
	}
	var written []string
	undo := func() {
		for _, p := range written {
			_ = os.Remove(p)
		}
	}
	for _, name := range pin.Files {
		p := winJoin(dir, name)
		if err := os.WriteFile(p, contents[name], 0o644); err != nil {
			undo()
			return fallback("a font file could not be written: " + err.Error())
		}
		written = append(written, p)
		value := strings.TrimSuffix(name, ".ttf") + " (TrueType)"
		if _, err := r.Run(ctx, "reg.exe", "add", fontsRegKey, "/v", value, "/t", "REG_SZ", "/d", p, "/f"); err != nil {
			undo()
			return fallback("the font could not be registered: " + err.Error())
		}
	}
	return FontResult{Face: NerdFace, Installed: true}
}

func readZipFile(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || path.Base(f.Name) != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("the font archive entry %s cannot be read: %w", name, err)
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		if err != nil {
			return nil, fmt.Errorf("the font archive entry %s cannot be read: %w", name, err)
		}
		return b, nil
	}
	return nil, fmt.Errorf("the font archive has no %s", name)
}
