package setupfile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func loadErr(t *testing.T, body string, want ...string) {
	t.Helper()
	p := write(t, body)
	_, err := Load(p)
	if err == nil {
		t.Fatalf("Load(%s) = nil error", body)
	}
	for _, w := range append(want, p) {
		if !strings.Contains(err.Error(), w) {
			t.Fatalf("err = %v, want it to contain %q", err, w)
		}
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	loadErr(t, `{"version":1,"profle":"full"}`, "profle")
}

func TestLoadRejectsNewerVersion(t *testing.T) {
	loadErr(t, `{"version":4}`, "newer than this umbra understands")
	// A newer manifest has fields this umbra does not know: the version is what to report.
	loadErr(t, `{"version":4,"shell":{"prompt":"x"}}`, "newer than this umbra understands")
}

func TestLoadRejectsMissingVersion(t *testing.T) {
	loadErr(t, `{"profile":"full"}`, "version")
}

func TestLoadRejectsBadValues(t *testing.T) {
	loadErr(t, `{"version":1,"profile":"max"}`, "max")
	loadErr(t, `{"version":1,"theme":"neon"}`, "neon")
	loadErr(t, `{"version":1} {"version":1}`, "after")
	loadErr(t, `{"version":1,"mode":"work"}`, "mode")
}

func TestLoadDefaultsProfile(t *testing.T) {
	m, err := Load(write(t, `{"version":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Profile != umbra.ProfileDefault || m.Theme != umbra.ThemeUmbra {
		t.Fatalf("m = %+v, want default profile and umbra theme", m)
	}
}

func TestSaveRoundTrips(t *testing.T) {
	p := filepath.Join(t.TempDir(), "umbra", "manifest.json")
	want := umbra.SetupManifest{Version: 1, Theme: umbra.ThemeVoid, Lang: "es", Profile: umbra.ProfileFull,
		Tools: umbra.ToolDelta{Add: []string{"claude"}, Remove: []string{"rust"}}}
	if err := Save(p, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != want.Theme || got.Lang != want.Lang || got.Profile != want.Profile ||
		strings.Join(got.Tools.Add, ",") != "claude" || strings.Join(got.Tools.Remove, ",") != "rust" {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// Windows has no permission bits: a writable file always reports 0666.
	if fi, err := os.Stat(p); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644) {
		t.Fatalf("stat: %v %v", fi, err)
	}
	if matches, _ := filepath.Glob(p + "*.tmp"); len(matches) != 0 {
		t.Fatalf("temp files left: %v", matches)
	}
}

func TestDefaultPath(t *testing.T) {
	env := umbra.Environment{ConfigDir: filepath.Join("x", "umbra")}
	if got := DefaultPath(env); got != filepath.Join("x", "umbra", "manifest.json") {
		t.Fatalf("DefaultPath = %q", got)
	}
}

func TestLoadMigratesVersion1And2(t *testing.T) {
	m, err := Load(write(t, `{"version":1,"profile":"full"}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != 3 || m.Shell.Name != umbra.ShellFish || m.Prompt != umbra.PromptEclipse || m.AI.Tools != nil {
		t.Fatalf("m = %+v, want version 3, fish, eclipse and nil ai.tools", m)
	}
	m2, err := Load(write(t, `{"version":2,"shell":{"name":"zsh"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if m2.Version != 3 || m2.Shell.Name != umbra.ShellZsh || m2.Prompt != umbra.PromptEclipse {
		t.Fatalf("m2 = %+v, want version 3, zsh and eclipse", m2)
	}
	loadErr(t, `{"version":3,"prompt":"invalid"}`, "invalid prompt style")
}

func TestLoadRejectsBadUser(t *testing.T) {
	for _, n := range []string{"Root", "root", "1abc", "a-b_c-", strings.Repeat("a", 33)} {
		loadErr(t, `{"version":2,"user":{"name":"`+n+`","create":true}}`, "user.name")
	}
	for _, n := range []string{"robert", "r_2-x"} {
		if _, err := Load(write(t, `{"version":2,"user":{"name":"`+n+`"}}`)); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
	}
}

func TestLoadRejectsUnknownShell(t *testing.T) {
	loadErr(t, `{"version":2,"shell":{"name":"tcsh"}}`, "shell.name")
}

// Which logins exist is the catalog's to say: the engine checks them (normalizeManifest).
func TestLoadLeavesLoginsToTheCatalog(t *testing.T) {
	if _, err := Load(write(t, `{"version":2,"logins":["svn"]}`)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRejectsMDSourceWithUnknownAgent(t *testing.T) {
	loadErr(t, `{"version":2,"ai":{"md_sources":[{"source":"x.md","agent":"vim"}]}}`, "md_sources")
}

func TestSecretsNeverMarshal(t *testing.T) {
	raw, err := json.Marshal(umbra.SetupOptions{Secrets: umbra.SetupSecrets{UserPassword: "pw1", SudoPassword: "pw2", JiraToken: "tok", JiraEmail: "a@b"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"pw1", "pw2", "tok", "a@b"} {
		if strings.Contains(string(raw), w) {
			t.Fatalf("%s leaked into %s", w, raw)
		}
	}
}

// An Orchestrator kept for later survives the file, a file without the field still loads, and one
// that does not use it does not mention it.
func TestAgentsLaterRoundTrips(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	want := umbra.SetupManifest{Version: 3, Prompt: umbra.PromptZen, Agents: umbra.SetupAgents{Orchestrator: true, Later: true}}
	if err := Save(p, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil || !got.Agents.Orchestrator || !got.Agents.Later || got.Prompt != umbra.PromptZen {
		t.Fatalf("got %+v, %v", got, err)
	}
	old, err := Load(write(t, `{"version":3,"agents":{"orchestrator":true}}`))
	if err != nil || !old.Agents.Orchestrator || old.Agents.Later {
		t.Fatalf("old = %+v, %v", old, err)
	}
	if err := Save(p, old); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(p); strings.Contains(string(raw), "later") {
		t.Fatalf("an unused later is written: %s", raw)
	}
}
