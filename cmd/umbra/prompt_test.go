package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestCLIPromptListAndSet(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")
	factory := factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})

	// Default list before any manifest exists marks eclipse active.
	var out, errBuf bytes.Buffer
	if rc := run([]string{"prompt", "list", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("prompt list rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "* eclipse") {
		t.Fatalf("expected eclipse active by default, got:\n%s", out.String())
	}

	// JSON list reports eclipse active.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"prompt", "list", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("prompt list --json rc=%d stderr=%s", rc, errBuf.String())
	}
	var listResp struct {
		Active string `json:"active"`
		Styles []struct {
			ID     string `json:"id"`
			Active bool   `json:"active"`
		} `json:"styles"`
	}
	if err := json.Unmarshal(out.Bytes(), &listResp); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if listResp.Active != "eclipse" || len(listResp.Styles) != 4 {
		t.Fatalf("unexpected list response: %+v", listResp)
	}

	// Invalid style exits 2.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"prompt", "set", "invalid", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 2 {
		t.Fatalf("expected rc=2 for invalid prompt style, got %d", rc)
	}

	// Set each valid style and check manifest v3 + starship.toml palettes.
	for _, style := range []string{"zen", "capsule", "orbit", "eclipse"} {
		out.Reset()
		errBuf.Reset()
		rc := run([]string{"prompt", "set", style, "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory)
		if rc != 0 {
			t.Fatalf("prompt set %s rc=%d stderr=%s", style, rc, errBuf.String())
		}
		manBytes, err := os.ReadFile(filepath.Join(home, ".config", "umbra", "manifest.json"))
		if err != nil {
			t.Fatalf("read manifest: %v", err)
		}
		var man umbra.SetupManifest
		if err := json.Unmarshal(manBytes, &man); err != nil {
			t.Fatalf("parse manifest: %v", err)
		}
		if man.Version != 3 || string(man.Prompt) != style {
			t.Fatalf("manifest = %+v, want version=3 prompt=%s", man, style)
		}
		starshipBytes, err := os.ReadFile(filepath.Join(home, ".config", "starship.toml"))
		if err != nil {
			t.Fatalf("read starship.toml: %v", err)
		}
		starship := string(starshipBytes)
		for _, pal := range []string{"[palettes.umbra]", "[palettes.void]", "[palettes.lux]"} {
			if !strings.Contains(starship, pal) {
				t.Errorf("starship.toml for %s missing %s", style, pal)
			}
		}
		if style == "zen" && !strings.Contains(starship, "$username$hostname$directory$git_branch$git_state$git_status$cmd_duration\n$python$character") {
			t.Errorf("expected zen format markers in starship.toml:\n%s", starship)
		}
	}

	// Set back to zen and verify prompt list marks zen active.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"prompt", "set", "zen", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("prompt set zen rc=%d stderr=%s", rc, errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"prompt", "list", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("prompt list rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "* zen") {
		t.Fatalf("expected zen active after set, got:\n%s", out.String())
	}
}

func TestCLIThemeSetPreservesPromptAndRespectsCustomOverride(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")
	factory := factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})

	var out, errBuf bytes.Buffer
	if rc := run([]string{"prompt", "set", "capsule", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("prompt set capsule rc=%d stderr=%s", rc, errBuf.String())
	}

	// theme set lux --json preserves prompt=capsule and updates palette.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"theme", "set", "lux", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("theme set lux rc=%d stderr=%s", rc, errBuf.String())
	}
	var resp struct {
		Theme  string `json:"theme"`
		Prompt string `json:"prompt"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if resp.Theme != "lux" || resp.Prompt != "capsule" {
		t.Fatalf("resp = %+v, want theme=lux prompt=capsule", resp)
	}
	starshipBytes, err := os.ReadFile(filepath.Join(home, ".config", "starship.toml"))
	if err != nil {
		t.Fatalf("read starship.toml: %v", err)
	}
	if !strings.Contains(string(starshipBytes), `palette = "lux"`) {
		t.Fatalf(`expected palette = "lux" in starship.toml:\n%s`, starshipBytes)
	}

	// theme set void updates palette to void and preserves capsule.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"theme", "set", "void", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("theme set void rc=%d stderr=%s", rc, errBuf.String())
	}
	starshipBytes, err = os.ReadFile(filepath.Join(home, ".config", "starship.toml"))
	if err != nil {
		t.Fatalf("read starship.toml: %v", err)
	}
	if !strings.Contains(string(starshipBytes), `palette = "void"`) {
		t.Fatalf(`expected palette = "void" in starship.toml:\n%s`, starshipBytes)
	}

	// Unmanaged custom override ~/.config/umbra/starship.toml is copied verbatim.
	customDir := filepath.Join(home, ".config", "umbra")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const custom = "# user custom starship\nformat = '$directory> '\n"
	if err := os.WriteFile(filepath.Join(customDir, "starship.toml"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"prompt", "set", "orbit", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("prompt set orbit rc=%d stderr=%s", rc, errBuf.String())
	}
	got, err := os.ReadFile(filepath.Join(home, ".config", "starship.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != custom {
		t.Fatalf("custom starship.toml was overwritten: got %q, want %q", got, custom)
	}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"theme", "set", "void", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("theme set void with custom override rc=%d stderr=%s", rc, errBuf.String())
	}
	got, err = os.ReadFile(filepath.Join(home, ".config", "starship.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != custom {
		t.Fatalf("custom starship.toml was overwritten by theme set: got %q, want %q", got, custom)
	}
}
