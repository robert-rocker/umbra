package fishplug

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTarGz(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for name, body := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallZshHappyPathAndOrder(t *testing.T) {
	plugins := []struct {
		repo, ref string
		files     map[string]string
	}{
		{
			repo: "mattmc3/antidote", ref: "v2.4.0",
			files: map[string]string{
				"antidote-2.4.0/antidote.zsh":       "# antidote\n",
				"antidote-2.4.0/.github/ci.yml":     "skip: true\n",
				"antidote-2.4.0/.gitattributes":     "skip\n",
			},
		},
		{
			repo: "Aloxaf/fzf-tab", ref: "v1.3.0",
			files: map[string]string{
				"fzf-tab-1.3.0/fzf-tab.plugin.zsh": "# fzf-tab\n",
			},
		},
		{
			repo: "zsh-users/zsh-completions", ref: "0.36.0",
			files: map[string]string{
				"zsh-completions-0.36.0/src/_umbra": "#compdef umbra\n",
			},
		},
		{
			repo: "zsh-users/zsh-autosuggestions", ref: "v0.7.1",
			files: map[string]string{
				"zsh-autosuggestions-0.7.1/zsh-autosuggestions.zsh": "# autosuggestions\n",
			},
		},
		{
			repo: "zdharma-continuum/fast-syntax-highlighting", ref: "v1.56",
			files: map[string]string{
				"fast-syntax-highlighting-1.56/fast-syntax-highlighting.plugin.zsh": "# fsh\n",
			},
		},
	}

	var pins []Pin
	blobs := map[string][]byte{}
	for _, p := range plugins {
		tgz := makeTarGz(t, p.files)
		sum, err := TarballAllChecksum(bytes.NewReader(tgz))
		if err != nil {
			t.Fatal(err)
		}
		url := "https://codeload.example/" + p.repo
		blobs[url] = tgz
		pins = append(pins, Pin{Repo: p.repo, Ref: p.ref, URL: url, SHA256: sum})
	}
	get := func(url string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(blobs[url])), nil
	}

	home := t.TempDir()
	// Pre-create a stale file that should be wiped when the repo dir is refreshed.
	stale := filepath.Join(home, ".local", "share", "antidote", "Aloxaf", "fzf-tab", "stale.zsh")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := InstallZsh(context.Background(), get, pins, home); err != nil {
		t.Fatalf("InstallZsh: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale plugin file was not cleared")
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "antidote", "mattmc3", "antidote", ".github", "ci.yml")); !os.IsNotExist(err) {
		t.Fatalf(".github metadata should have been excluded")
	}

	txtBytes, err := os.ReadFile(filepath.Join(home, ".config", "zsh", ".zsh_plugins.txt"))
	if err != nil {
		t.Fatal(err)
	}
	txt := string(txtBytes)
	if strings.Contains(txt, "mattmc3/antidote") {
		t.Fatalf(".zsh_plugins.txt should omit antidote manager itself:\n%s", txt)
	}
	if !strings.Contains(txt, "Aloxaf/fzf-tab\n") || !strings.Contains(txt, "zdharma-continuum/fast-syntax-highlighting\n") {
		t.Fatalf("unexpected .zsh_plugins.txt:\n%s", txt)
	}

	bundleBytes, err := os.ReadFile(filepath.Join(home, ".cache", "zsh", "plugins.zsh"))
	if err != nil {
		t.Fatal(err)
	}
	bundle := string(bundleBytes)
	tabIdx := strings.Index(bundle, "Aloxaf/fzf-tab/fzf-tab.plugin.zsh")
	autoIdx := strings.Index(bundle, "zsh-users/zsh-autosuggestions/zsh-autosuggestions.zsh")
	fshIdx := strings.Index(bundle, "zdharma-continuum/fast-syntax-highlighting/fast-syntax-highlighting.plugin.zsh")
	if tabIdx < 0 || autoIdx < 0 || fshIdx < 0 || !(tabIdx < autoIdx && autoIdx < fshIdx) {
		t.Fatalf("wrong load order in static bundle:\n%s", bundle)
	}
}

func TestInstallZshChecksumMismatchWritesNothing(t *testing.T) {
	tgz := makeTarGz(t, map[string]string{"fzf-tab-1.3.0/fzf-tab.plugin.zsh": "# fzf-tab\n"})
	pins := []Pin{{
		Repo:   "Aloxaf/fzf-tab",
		Ref:    "v1.3.0",
		URL:    "https://codeload.example/fzf-tab",
		SHA256: strings.Repeat("a", 64),
	}}
	get := func(string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(tgz)), nil
	}
	home := t.TempDir()
	err := InstallZsh(context.Background(), get, pins, home)
	if err == nil || !strings.Contains(err.Error(), "Aloxaf/fzf-tab@v1.3.0") {
		t.Fatalf("expected mismatch naming repo@ref, got %v", err)
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 {
		t.Fatalf("expected nothing written on checksum mismatch, found %v", entries)
	}
}

func TestExtractAllRejectsTraversalAndBomb(t *testing.T) {
	bad := makeTarGz(t, map[string]string{"pkg/../evil": "boom"})
	if _, err := ExtractAll(bytes.NewReader(bad)); err == nil {
		t.Fatal("expected traversal error")
	}

	abs := makeTarGz(t, map[string]string{"/etc/passwd": "boom"})
	if _, err := ExtractAll(bytes.NewReader(abs)); err == nil {
		t.Fatal("expected absolute path error")
	}

	orig := maxExtracted
	maxExtracted = 16
	defer func() { maxExtracted = orig }()
	big := makeTarGz(t, map[string]string{"pkg/big.zsh": strings.Repeat("x", 64)})
	if _, err := ExtractAll(bytes.NewReader(big)); err == nil {
		t.Fatal("expected maxExtracted limit error")
	}
}
