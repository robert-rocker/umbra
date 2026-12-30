package winsys

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/robert-rocker/umbra/manifests"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

type call struct {
	name string
	args []string
}

type fakeRunner struct {
	calls []call
	fn    func(c call) (string, error)
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	c := call{name, args}
	f.calls = append(f.calls, c)
	if f.fn != nil {
		return f.fn(c)
	}
	return "", nil
}
func (f *fakeRunner) LookPath(string) bool { return true }

func TestElevateArgs(t *testing.T) {
	r := &fakeRunner{}
	code, err := Elevate(context.Background(), r, `C:\umbra.exe`, "--flag", "it's")
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	want := []call{{"powershell.exe", []string{"-NoProfile", "-NonInteractive", "-Command",
		`try { $p = Start-Process -FilePath 'C:\umbra.exe' -ArgumentList '--flag','it''s' -Verb RunAs -Wait -PassThru -ErrorAction Stop } ` +
			`catch { if ($_.Exception.NativeErrorCode -eq 1223 -or $_.Exception.InnerException.NativeErrorCode -eq 1223) { exit 1223 }; throw }; ` +
			`exit $p.ExitCode`}}}
	if !reflect.DeepEqual(r.calls, want) {
		t.Fatalf("got %#v", r.calls)
	}
}

func TestElevateDeclined(t *testing.T) {
	r := &fakeRunner{fn: func(call) (string, error) {
		return "Start-Process : This command cannot be run due to the error: The operation was canceled by the user.", errors.New("exit status 1")
	}}
	if _, err := Elevate(context.Background(), r, "x.exe"); !errors.Is(err, ErrDeclined) {
		t.Fatalf("err = %v", err)
	}
}

// exitError is an exit status as the Runner wraps it: errors.As finds its ExitCode.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitError) ExitCode() int { return int(e) }

// A declined prompt on a localized Windows: the wrapper exits 1223 (ERROR_CANCELLED) and the
// output holds no English (final-review I2).
func TestElevateDeclinedLocalized(t *testing.T) {
	r := &fakeRunner{fn: func(call) (string, error) {
		return "Start-Process : Dieser Befehl kann aufgrund des folgenden Fehlers nicht ausgef\u00fchrt werden: Der Vorgang wurde vom Benutzer abgebrochen.",
			fmt.Errorf("powershell.exe -Command ...: %w (...)", exitError(1223))
	}}
	if _, err := Elevate(context.Background(), r, "x.exe"); !errors.Is(err, ErrDeclined) {
		t.Fatalf("err = %v", err)
	}
	// Any other exit code is the elevated program's.
	r = &fakeRunner{fn: func(call) (string, error) { return "", fmt.Errorf("x: %w", exitError(5)) }}
	if code, err := Elevate(context.Background(), r, "x.exe"); code != 5 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
}

func TestRunOnceArgs(t *testing.T) {
	r := &fakeRunner{}
	if err := RegisterRunOnce(context.Background(), r, `C:\umbra.exe setup`); err != nil {
		t.Fatal(err)
	}
	want := []call{{"reg.exe", []string{"add", `HKCU\Software\Microsoft\Windows\CurrentVersion\RunOnce`, "/v", "umbra", "/t", "REG_SZ", "/d", `C:\umbra.exe setup`, "/f"}}}
	if !reflect.DeepEqual(r.calls, want) {
		t.Fatalf("got %#v", r.calls)
	}
	r2 := &fakeRunner{}
	if err := ClearRunOnce(context.Background(), r2); err != nil {
		t.Fatal(err)
	}
	if len(r2.calls) != 2 || r2.calls[1].args[0] != "delete" {
		t.Fatalf("got %#v", r2.calls)
	}
}

func TestClearRunOnceMissingIsNotAnError(t *testing.T) {
	r := &fakeRunner{fn: func(c call) (string, error) {
		if c.args[0] == "query" {
			return "ERROR: The system was unable to find the specified registry key or value.", errors.New("exit status 1")
		}
		return "", nil
	}}
	if err := ClearRunOnce(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("delete must not run: %#v", r.calls)
	}
}

var fontFiles = []string{"JetBrainsMonoNerdFont-Regular.ttf", "JetBrainsMonoNerdFont-Bold.ttf", "JetBrainsMonoNerdFont-Italic.ttf", "JetBrainsMonoNerdFont-BoldItalic.ttf"}

func buildZip(t *testing.T) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range append([]string{"OFL.txt"}, fontFiles...) {
		w, _ := zw.Create(n)
		w.Write([]byte("data-" + n))
	}
	zw.Close()
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestFontInstallsFourFiles(t *testing.T) {
	data, sum := buildZip(t)
	dir := t.TempDir()
	r := &fakeRunner{}
	res := InstallFont(context.Background(), r, func(string) ([]byte, error) { return data, nil }, dir, FontPin{URL: "u", SHA256: sum, Files: fontFiles})
	if !res.Installed || res.Face != "JetBrainsMono Nerd Font" {
		t.Fatalf("res = %+v", res)
	}
	if len(r.calls) != 4 {
		t.Fatalf("calls = %#v", r.calls)
	}
	for i, n := range fontFiles {
		p := filepath.Join(dir, "Microsoft", "Windows", "Fonts", n)
		b, err := os.ReadFile(p)
		if err != nil || string(b) != "data-"+n {
			t.Fatalf("%s: %v %q", n, err, b)
		}
		want := call{"reg.exe", []string{"add", `HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts`, "/v", strings.TrimSuffix(n, ".ttf") + " (TrueType)", "/t", "REG_SZ", "/d", p, "/f"}}
		if !reflect.DeepEqual(r.calls[i], want) {
			t.Fatalf("call %d = %#v", i, r.calls[i])
		}
	}
}

func TestFontPinEmptyFallsBack(t *testing.T) {
	r := &fakeRunner{}
	res := InstallFont(context.Background(), r, func(string) ([]byte, error) { t.Fatal("must not download"); return nil, nil }, t.TempDir(), FontPin{URL: "u", Files: fontFiles})
	if res.Installed || res.Face != "Cascadia Mono" || res.Reason != "the font is not pinned yet" || len(r.calls) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

func TestFontChecksumMismatch(t *testing.T) {
	data, _ := buildZip(t)
	dir := t.TempDir()
	r := &fakeRunner{}
	res := InstallFont(context.Background(), r, func(string) ([]byte, error) { return data, nil }, dir, FontPin{URL: "u", SHA256: strings.Repeat("0", 64), Files: fontFiles})
	if res.Installed || res.Face != "Cascadia Mono" || res.Reason == "" {
		t.Fatalf("res = %+v", res)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 || len(r.calls) != 0 {
		t.Fatalf("something was written: %v %v", ents, r.calls)
	}
}

func TestFontDownloadFails(t *testing.T) {
	dir := t.TempDir()
	res := InstallFont(context.Background(), &fakeRunner{}, func(string) ([]byte, error) { return nil, errors.New("offline") }, dir, FontPin{URL: "u", SHA256: strings.Repeat("0", 64), Files: fontFiles})
	if res.Installed || res.Face != "Cascadia Mono" || !strings.Contains(res.Reason, "offline") {
		t.Fatalf("res = %+v", res)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatal("something was written")
	}
}

func TestLoadFontPin(t *testing.T) {
	p, err := LoadFontPin(manifests.FS)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.URL, "v3.5.1/JetBrainsMono.zip") || p.SHA256 != "" || len(p.Files) != 4 {
		t.Fatalf("pin = %+v", p)
	}
	if _, err := LoadFontPin(fstest.MapFS{}); err == nil {
		t.Fatal("want error")
	}
}

func TestFragmentGolden(t *testing.T) {
	got, err := Fragment("Ubuntu-24.04", umbra.ThemeVoid, "JetBrainsMono Nerd Font")
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "wt-fragment.json")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		os.WriteFile(golden, got, 0o644)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("fragment differs from golden:\n%s", got)
	}
	var doc struct {
		Profiles []map[string]any  `json:"profiles"`
		Schemes  []json.RawMessage `json:"schemes"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Profiles) != 2 || len(doc.Schemes) != 3 {
		t.Fatalf("profiles=%d schemes=%d", len(doc.Profiles), len(doc.Schemes))
	}
	for i, f := range []string{"umbra.json", "umbra-void.json", "umbra-lux.json"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "themes", "terminals", "windows-terminal", f))
		if err != nil {
			t.Fatal(err)
		}
		var a, b any
		json.Unmarshal(raw, &a)
		json.Unmarshal(doc.Schemes[i], &b)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("scheme %s differs from the generated file", f)
		}
	}
	p := doc.Profiles[0]
	if _, hasName := p["name"]; hasName {
		t.Fatalf("WSL update profile must omit name to avoid duplicate profiles: %v", p)
	}
	if p["updates"] != WSLProfileGUID("Ubuntu-24.04") || p["commandline"] != "wsl.exe -d Ubuntu-24.04 --cd ~" || p["colorScheme"] != "Umbra Void" {
		t.Fatalf("profile = %v", p)
	}
	if doc.Profiles[1]["updates"] != MicrosoftWSLFragmentGUID("Ubuntu-24.04") {
		t.Fatalf("second profile = %v", doc.Profiles[1])
	}
	if _, err := Fragment("x", umbra.ThemeVariant("nope"), "f"); err == nil {
		t.Fatal("want error for an unknown variant")
	}
}

func TestWSLProfileGUIDAndDiscovery(t *testing.T) {
	if got := WSLProfileGUID("Ubuntu"); got != "{2c4de342-38b7-51cf-b940-2309a097f518}" {
		t.Fatalf("WSLProfileGUID(Ubuntu) = %s, want {2c4de342-38b7-51cf-b940-2309a097f518}", got)
	}
	lad := t.TempDir()
	pd := t.TempDir()
	fragDir := filepath.Join(pd, "Microsoft", "Windows Terminal", "Fragments", "Microsoft.WSL")
	os.MkdirAll(fragDir, 0o755)
	os.WriteFile(filepath.Join(fragDir, "fedora.json"), []byte(`{"profiles":[{"guid":"{AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE}","name":"umbra-fedora"}]}`), 0o644)
	settingsPath := filepath.Join(append([]string{lad}, settingsRel[0]...)...)
	os.MkdirAll(filepath.Dir(settingsPath), 0o755)
	os.WriteFile(settingsPath, []byte(`{"profiles":{"list":[{"guid":"{11111111-2222-3333-4444-555555555555}","name":"umbra-fedora"},{"guid":"{99999999-0000-0000-0000-000000000000}","name":"Umbra - umbra-fedora"}]}}`), 0o644)
	guids := DiscoverWSLProfileGUIDs(lad, pd, "umbra-fedora")
	want := []string{"{aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee}", "{11111111-2222-3333-4444-555555555555}", WSLProfileGUID("umbra-fedora")}
	if !reflect.DeepEqual(guids, want) {
		t.Fatalf("guids = %v, want %v", guids, want)
	}
}

func TestWriteDistroFragmentPrunesLegacyDuplicate(t *testing.T) {
	lad := t.TempDir()
	legacy := `{"profiles":[{"name":"Umbra - umbra-fedora","commandline":"wsl.exe -d umbra-fedora --cd ~"}],"schemes":[]}`
	legacyPath, err := WriteFragment(lad, []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	data, err := Fragment("umbra-fedora", umbra.ThemeUmbra, "JetBrainsMono Nerd Font")
	if err != nil {
		t.Fatal(err)
	}
	p, err := WriteDistroFragment(lad, "umbra-fedora", data)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "umbra-umbra-fedora.json" {
		t.Fatalf("path = %s", p)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy duplicate fragment should be removed when emptied: %v", err)
	}
}

func TestWriteAndRemoveFragment(t *testing.T) {
	dir := t.TempDir()
	p, err := WriteFragment(dir, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "Microsoft", "Windows Terminal", "Fragments", "Umbra", "umbra.json"); p != want {
		t.Fatalf("path = %s", p)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "{}" {
		t.Fatalf("%v %q", err, b)
	}
	if err := RemoveFragment(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(p)); !os.IsNotExist(err) {
		t.Fatal("folder still there")
	}
	if err := RemoveFragment(dir); err != nil {
		t.Fatalf("second remove: %v", err)
	}
}

func TestDefaultsHint(t *testing.T) {
	dir := t.TempDir()
	put := func(rel []string, s string) {
		p := filepath.Join(append([]string{dir}, rel...)...)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	if got := DefaultsHint(dir); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	put(settingsRel[0], `{"profiles":{"defaults":{"colorScheme":"tokyonight","font":{"face":"FiraCode Nerd Font"}}}}`)
	got := DefaultsHint(dir)
	if len(got) != 2 || !strings.Contains(got[0], "tokyonight") || !strings.Contains(got[1], "FiraCode Nerd Font") {
		t.Fatalf("got %v", got)
	}
	// JSONC: WT allows comments and trailing commas; they are stripped and still parse.
	put(settingsRel[1], "{\n // c\n \"profiles\": {\"defaults\": {\"colorScheme\": \"x//y\", /* b */ },},\n}")
	got = DefaultsHint(dir)
	if len(got) != 3 || !strings.Contains(got[2], "x//y") {
		t.Fatalf("jsonc got %v", got)
	}
	// Unparsable: no hint, no panic.
	put(settingsRel[2], `{"profiles": {`)
	if len(DefaultsHint(dir)) != 3 {
		t.Fatal("broken file must add nothing")
	}
}

func TestFragmentWithUser(t *testing.T) {
	got, err := FragmentWithUser("archlinux", "tester", umbra.ThemeUmbra, "JetBrainsMono Nerd Font")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Profiles []map[string]any `json:"profiles"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatal(err)
	}
	cmd, _ := doc.Profiles[0]["commandline"].(string)
	if cmd != "wsl.exe -d archlinux -u tester --cd ~" {
		t.Fatalf("commandline = %q", cmd)
	}
	if strings.Contains(cmd, `"`) {
		t.Fatalf("commandline contains double quote: %q", cmd)
	}
	for _, bad := range []string{"root", "bad-", "BadUpper", "a b", "a;rm", "-a", strings.Repeat("a", 33)} {
		if _, err := FragmentWithUser("archlinux", bad, umbra.ThemeUmbra, "JetBrainsMono Nerd Font"); err == nil {
			t.Errorf("expected error for invalid user %q", bad)
		}
	}
	if _, err := FragmentWithUser(`arch"x`, "tester", umbra.ThemeUmbra, "JetBrainsMono Nerd Font"); err == nil {
		t.Error("expected error for distro containing double quote")
	}
}

func TestUpdateFragmentUser(t *testing.T) {
	dir := t.TempDir()
	// Missing file is a no-op.
	if err := UpdateFragmentUser(dir, "archlinux", "tester"); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	data, err := Fragment("archlinux", umbra.ThemeVoid, "JetBrainsMono Nerd Font")
	if err != nil {
		t.Fatal(err)
	}
	p, err := WriteDistroFragment(dir, "archlinux", data)
	if err != nil {
		t.Fatal(err)
	}
	// Bad names fail without touching the file.
	for _, bad := range []string{"", "root", "bad-", "BadUser", "a b"} {
		if err := UpdateFragmentUser(dir, "archlinux", bad); err == nil {
			t.Errorf("expected error for bad user %q", bad)
		}
	}
	afterBad, _ := os.ReadFile(p)
	if string(afterBad) != string(data) {
		t.Fatal("fragment modified after invalid user")
	}
	if err := UpdateFragmentUser(dir, "archlinux", "tester"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Profiles []struct {
			Updates     string         `json:"updates"`
			Commandline string         `json:"commandline"`
			ColorScheme string         `json:"colorScheme"`
			Font        map[string]any `json:"font"`
		} `json:"profiles"`
		Schemes []json.RawMessage `json:"schemes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Profiles) != 2 || doc.Profiles[0].Commandline != "wsl.exe -d archlinux -u tester --cd ~" || doc.Profiles[1].Commandline != "wsl.exe -d archlinux -u tester --cd ~" {
		t.Fatalf("profiles = %+v", doc.Profiles)
	}
	if doc.Profiles[0].ColorScheme != "Umbra Void" || doc.Profiles[0].Font["face"] != "JetBrainsMono Nerd Font" {
		t.Fatalf("profile metadata changed: %+v", doc.Profiles[0])
	}
	if len(doc.Schemes) != 3 {
		t.Fatalf("schemes count = %d, want 3", len(doc.Schemes))
	}
	// Idempotent re-run.
	if err := UpdateFragmentUser(dir, "archlinux", "tester"); err != nil {
		t.Fatal(err)
	}
}
