// Package fishplug installs Umbra's pinned fish plugins (fisher, fzf.fish, autopair.fish) from
// GitHub tag tarballs, without fisher and without the GitHub API (D29).
//
// Each pin carries a content checksum, not the tarball's sha256: GitHub does not promise
// byte-stable tarballs, but the files a plugin ships do not change under a tag. The checksum is
// sha256 over the UTF-8 text made of one line per file Install would extract, sorted by
// relative path: "<relative path>\t<hex sha256 of the file>\n". scripts/fish-pins.sh computes
// the same checksum from a git clone.
package fishplug

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Pin is one plugin at one tag: the codeload tarball URL and the content checksum of what is
// extracted from it.
type Pin struct {
	Repo   string `json:"repo"`
	Ref    string `json:"ref"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// Dirs are the directories of a plugin that are installed; everything else is left out.
var Dirs = []string{"functions", "conf.d", "completions"}

// maxTarball bounds what is read from one download.
const maxTarball = 64 << 20

// maxExtracted bounds everything one tarball decompresses to, so a small download cannot
// expand without limit. A variable for tests.
var maxExtracted int64 = 64 << 20

// retired are plugins Umbra once installed: the line it wrote into fish_plugins, and their files.
var retired = []struct {
	pin   string
	files []string
}{
	// It starts powershell.exe for each notification, which reads the Windows profile and fails
	// where company policy blocks scripts.
	{"franciscolourenco/done@1.21.1", []string{"conf.d/done.fish"}},
}

// Prune removes the retired plugins Umbra put into configDir and returns their pins. A plugin the
// person installed is theirs: fish_plugins does not list it with Umbra's exact pin.
func Prune(configDir string) ([]string, error) {
	list := filepath.Join(configDir, "fish_plugins")
	raw, err := os.ReadFile(list)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pruned []string
	lines := strings.SplitAfter(string(raw), "\n")
	for _, r := range retired {
		i := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == r.pin })
		if i < 0 {
			continue
		}
		for _, f := range r.files {
			if err := os.Remove(filepath.Join(configDir, filepath.FromSlash(f))); err != nil && !errors.Is(err, os.ErrNotExist) {
				return pruned, fmt.Errorf("remove fish plugin %s: %w", r.pin, err)
			}
		}
		lines = slices.Delete(lines, i, i+1)
		pruned = append(pruned, r.pin)
	}
	if len(pruned) == 0 {
		return nil, nil
	}
	return pruned, os.WriteFile(list, []byte(strings.Join(lines, "")), 0o644)
}

// Install prunes the retired plugins, then downloads every pin and checks its content checksum before it writes any: one
// mismatch fails the install and names the repo. It then extracts each plugin's functions/,
// conf.d/ and completions/ into configDir and writes configDir/fish_plugins.
func Install(ctx context.Context, get func(url string) (io.ReadCloser, error), pins []Pin, configDir string) error {
	if _, err := Prune(configDir); err != nil {
		return err
	}
	all := make([]map[string][]byte, len(pins))
	for i, p := range pins {
		if err := ctx.Err(); err != nil {
			return err
		}
		files, err := fetch(get, p)
		if err != nil {
			return fmt.Errorf("fish plugin %s: %w", p.Repo, err)
		}
		if got := ContentChecksum(files); got != p.SHA256 {
			return fmt.Errorf("fish plugin %s@%s: checksum mismatch (got %s, pinned %s)", p.Repo, p.Ref, got, p.SHA256)
		}
		all[i] = files
	}
	for i, files := range all {
		for rel, data := range files {
			dst := filepath.Join(configDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return fmt.Errorf("fish plugin %s: %w", pins[i].Repo, err)
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return fmt.Errorf("fish plugin %s: %w", pins[i].Repo, err)
			}
		}
	}
	var list strings.Builder
	for _, p := range pins {
		list.WriteString(p.Repo + "@" + p.Ref + "\n")
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(configDir, "fish_plugins"), []byte(list.String()), 0o644)
}

func fetch(get func(string) (io.ReadCloser, error), p Pin) (map[string][]byte, error) {
	rc, err := get(p.URL)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return Extract(rc)
}

// Extract reads a gzipped tarball fully in memory and returns the files Install would write,
// by slash-separated path relative to the fish config directory. Entries with a ".." element
// or an absolute path are refused.
func Extract(r io.Reader) (map[string][]byte, error) {
	zr, err := gzip.NewReader(io.LimitReader(r, maxTarball))
	if err != nil {
		return nil, fmt.Errorf("not a gzip tarball: %w", err)
	}
	body := &io.LimitedReader{R: zr, N: maxExtracted + 1}
	tr := tar.NewReader(body)
	files := map[string][]byte{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) && body.N > 0 {
			return files, nil
		}
		if body.N <= 0 {
			return nil, fmt.Errorf("tarball decompresses to more than %d bytes", maxExtracted)
		}
		if err != nil {
			return nil, fmt.Errorf("read tarball: %w", err)
		}
		name := strings.ReplaceAll(h.Name, `\`, "/")
		for _, el := range strings.Split(name, "/") {
			if el == ".." {
				return nil, fmt.Errorf("tarball entry %q escapes the plugin directory", h.Name)
			}
		}
		if strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("tarball entry %q is an absolute path", h.Name)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		_, rel, ok := strings.Cut(path.Clean(name), "/") // strip the top directory
		if !ok || !installed(rel) {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxTarball))
		if err != nil {
			if body.N <= 0 {
				return nil, fmt.Errorf("tarball decompresses to more than %d bytes", maxExtracted)
			}
			return nil, fmt.Errorf("read %s: %w", h.Name, err)
		}
		files[rel] = data
	}
}

// installed reports whether a path relative to the plugin root is one Install extracts.
func installed(rel string) bool {
	for _, d := range Dirs {
		if strings.HasPrefix(rel, d+"/") {
			return true
		}
	}
	return false
}

// ContentChecksum is the pin checksum of files (relative path to content).
func ContentChecksum(files map[string][]byte) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	for _, p := range paths {
		sum := sha256.Sum256(files[p])
		fmt.Fprintf(&b, "%s\t%s\n", p, hex.EncodeToString(sum[:]))
	}
	sum := sha256.Sum256(b.Bytes())
	return hex.EncodeToString(sum[:])
}

// TarballChecksum is the pin checksum of what a tarball would extract.
func TarballChecksum(r io.Reader) (string, error) {
	files, err := Extract(r)
	if err != nil {
		return "", err
	}
	return ContentChecksum(files), nil
}
