package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestCLICheatOfflineJSONAndInsert(t *testing.T) {
	origTTY := ttyAvailable
	ttyAvailable = func() bool { return false }
	defer func() { ttyAvailable = origTTY }()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")
	factory := factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})

	// JSON list returns curated entries.
	var out, errBuf bytes.Buffer
	if rc := run([]string{"cheat", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("cheat --json rc=%d stderr=%s", rc, errBuf.String())
	}
	var entries []umbra.CheatEntry
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if len(entries) < 20 {
		t.Fatalf("expected curated cheatsheet entries, got %d", len(entries))
	}

	// Category filter with invalid value exits 2.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"cheat", "--category", "bogus", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 2 {
		t.Fatalf("expected rc=2 for invalid category, got %d", rc)
	}

	// --insert prints only the matched command.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"cheat", "--insert", "--home-dir", home, "--state-dir", state, "doctor"}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("cheat --insert doctor rc=%d stderr=%s", rc, errBuf.String())
	}
	if got := strings.TrimSpace(out.String()); got != "umbra doctor" {
		t.Fatalf("cheat --insert doctor = %q, want %q", got, "umbra doctor")
	}

	// Query formatting prints title and summary.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"cheat", "--home-dir", home, "--state-dir", state, "fzf"}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("cheat fzf rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "fzf") {
		t.Fatalf("expected fzf details, got:\n%s", out.String())
	}
}
