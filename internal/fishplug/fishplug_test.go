package fishplug

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func tarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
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

func serve(tars map[string][]byte) func(string) (io.ReadCloser, error) {
	return func(url string) (io.ReadCloser, error) {
		b, ok := tars[url]
		if !ok {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}
}

func fisherTar(t *testing.T) []byte {
	return tarball(t, map[string]string{
		"fisher-4.4.8/functions/fisher.fish": "function fisher; end\n",
		"fisher-4.4.8/README.md":             "docs\n",
	})
}

func pinFor(t *testing.T, tgz []byte) Pin {
	t.Helper()
	sum, err := TarballChecksum(bytes.NewReader(tgz))
	if err != nil {
		t.Fatal(err)
	}
	return Pin{Repo: "jorgebucaran/fisher", Ref: "4.4.8", URL: "https://codeload.example/fisher", SHA256: sum}
}

func TestInstallRefusesAChecksumMismatch(t *testing.T) {
	tgz := fisherTar(t)
	pin := pinFor(t, tgz)
	pin.SHA256 = strings.Repeat("0", 64)
	dir := filepath.Join(t.TempDir(), "fish")
	err := Install(context.Background(), serve(map[string][]byte{pin.URL: tgz}), []Pin{pin}, dir)
	if err == nil || !strings.Contains(err.Error(), "jorgebucaran/fisher") || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want a checksum error naming the repo", err)
	}
	if _, serr := os.Stat(dir); !os.IsNotExist(serr) {
		t.Fatalf("configDir exists after a mismatch: %v", serr)
	}
}

func TestInstallWritesNothingWhenALaterPinMismatches(t *testing.T) {
	tgz := fisherTar(t)
	good := pinFor(t, tgz)
	bad := Pin{Repo: "a/b", Ref: "1", URL: "https://codeload.example/b", SHA256: strings.Repeat("1", 64)}
	dir := filepath.Join(t.TempDir(), "fish")
	err := Install(context.Background(), serve(map[string][]byte{good.URL: tgz, bad.URL: tgz}), []Pin{good, bad}, dir)
	if err == nil || !strings.Contains(err.Error(), "a/b") {
		t.Fatalf("err = %v", err)
	}
	if _, serr := os.Stat(dir); !os.IsNotExist(serr) {
		t.Fatal("the first plugin was written before the second was checked")
	}
}

func TestInstallExtractsAndWritesFishPlugins(t *testing.T) {
	tgz := fisherTar(t)
	pin := pinFor(t, tgz)
	dir := t.TempDir()
	if err := Install(context.Background(), serve(map[string][]byte{pin.URL: tgz}), []Pin{pin}, dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "functions", "fisher.fish"))
	if err != nil || string(got) != "function fisher; end\n" {
		t.Fatalf("functions/fisher.fish = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); !os.IsNotExist(err) {
		t.Fatalf("README.md was extracted: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "fish_plugins")); string(b) != "jorgebucaran/fisher@4.4.8\n" {
		t.Fatalf("fish_plugins = %q", b)
	}
}

func TestInstallRefusesPathTraversal(t *testing.T) {
	tgz := tarball(t, map[string]string{"x-1/functions/../../../evil.fish": "boom\n"})
	pin := Pin{Repo: "a/b", Ref: "1", URL: "https://codeload.example/b", SHA256: strings.Repeat("0", 64)}
	root := t.TempDir()
	dir := filepath.Join(root, "cfg", "fish")
	err := Install(context.Background(), serve(map[string][]byte{pin.URL: tgz}), []Pin{pin}, dir)
	if err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("err = %v, want a traversal refusal", err)
	}
	if _, serr := os.Stat(filepath.Join(root, "evil.fish")); !os.IsNotExist(serr) {
		t.Fatal("a file was written outside configDir")
	}
}

// The pins are computed by scripts/fish-pins.sh from a git checkout and verified here from a
// tarball: both must follow one rule.
func TestChecksumAgreesWithTheScript(t *testing.T) {
	files := map[string]string{
		"p-1/functions/a.fish":       "a\n",
		"p-1/functions/sub/b.fish":   "b\n",
		"p-1/conf.d/c.fish":          "c\n",
		"p-1/completions/d.fish":     "d\n",
		"p-1/README.md":              "ignored\n",
		"p-1/tests/functions/e.fish": "ignored\n",
	}
	fromTar, err := TarballChecksum(bytes.NewReader(tarball(t, files)))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, body := range files {
		_, rel, _ := strings.Cut(name, "/")
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A symlink is not a regular file: neither side counts it.
	_ = os.Symlink("a.fish", filepath.Join(dir, "functions", "link.fish"))

	m := map[string][]byte{}
	for _, d := range Dirs {
		_ = filepath.WalkDir(filepath.Join(dir, d), func(p string, e os.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				rel, _ := filepath.Rel(dir, p)
				b, _ := os.ReadFile(p)
				m[filepath.ToSlash(rel)] = b
			}
			return nil
		})
	}
	if got := ContentChecksum(m); got != fromTar {
		t.Fatalf("directory checksum %s != tarball checksum %s", got, fromTar)
	}

	script, _ := filepath.Abs(filepath.Join("..", "..", "scripts", "fish-pins.sh"))
	if _, err := os.Stat(script); err != nil {
		t.Skip("scripts/fish-pins.sh is not in this tree (the published mirror has no operator scripts)")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	out, err := exec.Command("bash", script, "--sum", dir).Output()
	if err != nil {
		t.Fatalf("fish-pins.sh --sum: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != fromTar {
		t.Fatalf("script checksum %s != Go checksum %s", got, fromTar)
	}
}

func TestInstallRefusesATarballThatDecompressesTooMuch(t *testing.T) {
	old := maxExtracted
	maxExtracted = 1000
	defer func() { maxExtracted = old }()
	tgz := tarball(t, map[string]string{"x-1/functions/big.fish": strings.Repeat("a", 5000)})
	pin := Pin{Repo: "a/b", Ref: "1", URL: "https://codeload.example/b", SHA256: strings.Repeat("0", 64)}
	dir := filepath.Join(t.TempDir(), "fish")
	err := Install(context.Background(), serve(map[string][]byte{pin.URL: tgz}), []Pin{pin}, dir)
	if err == nil || !strings.Contains(err.Error(), "a/b") || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("err = %v, want a size refusal naming the repo", err)
	}
	if _, serr := os.Stat(dir); !os.IsNotExist(serr) {
		t.Fatal("something was written")
	}
}

// done starts powershell.exe in WSL: the copy Umbra installed goes, one the person added stays.
func TestPruneRemovesOnlyWhatUmbraInstalled(t *testing.T) {
	setup := func(list string) (dir, file string) {
		dir = t.TempDir()
		file = filepath.Join(dir, "conf.d", "done.fish")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		for p, body := range map[string]string{file: "# done\n", filepath.Join(dir, "fish_plugins"): list} {
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir, file
	}
	dir, file := setup("jorgebucaran/fisher@4.4.8\nfranciscolourenco/done@1.21.1\nmine/plugin\n")
	pruned, err := Prune(dir)
	if err != nil || len(pruned) != 1 {
		t.Fatalf("pruned = %v, %v", pruned, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("done.fish is still there: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "fish_plugins")); string(b) != "jorgebucaran/fisher@4.4.8\nmine/plugin\n" {
		t.Fatalf("fish_plugins = %q", b)
	}
	if pruned, err := Prune(dir); err != nil || pruned != nil {
		t.Fatalf("second prune = %v, %v", pruned, err)
	}

	dir, file = setup("franciscolourenco/done\n")
	if pruned, err := Prune(dir); err != nil || pruned != nil {
		t.Fatalf("the person's plugin: pruned = %v, %v", pruned, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the person's done.fish is gone: %v", err)
	}
	if pruned, err := Prune(t.TempDir()); err != nil || pruned != nil {
		t.Fatalf("no fish_plugins: %v, %v", pruned, err)
	}

	// The sync prunes too, even when the network then fails.
	dir, file = setup("franciscolourenco/done@1.21.1\n")
	tgz := fisherTar(t)
	if err := Install(context.Background(), serve(nil), []Pin{pinFor(t, tgz)}, dir); err == nil {
		t.Fatal("install without a server worked")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("done.fish survived the sync: %v", err)
	}
}
