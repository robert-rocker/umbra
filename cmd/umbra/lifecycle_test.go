package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

func TestCLIToolListInfoAddRemoveAndWorkPolicy(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")
	if err := deploy.WriteMode(state, umbra.ModeWork); err != nil {
		t.Fatal(err)
	}
	factory := factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})

	// list --json includes ripgrep and marks opencode blocked in work Mode.
	var out, errBuf bytes.Buffer
	if rc := run([]string{"tool", "list", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("tool list rc=%d stderr=%s", rc, errBuf.String())
	}
	var tools []umbra.ToolInfo
	if err := json.Unmarshal(out.Bytes(), &tools); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	var sawOpenCodeBlocked bool
	for _, ti := range tools {
		if ti.ID == "opencode" && !ti.WorkSafe && ti.BlockedReason != "" {
			sawOpenCodeBlocked = true
		}
	}
	if !sawOpenCodeBlocked {
		t.Fatal("expected opencode to be blocked in work Mode")
	}

	// info ripgrep
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tool", "info", "ripgrep", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("tool info ripgrep rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "mise_pkg:") {
		t.Fatalf("unexpected info output:\n%s", out.String())
	}

	// add opencode refused by work Mode policy (Rule A5).
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tool", "add", "opencode", "--dry-run", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc == 0 {
		t.Fatalf("expected work Mode to refuse opencode, got rc=0 out=%s", out.String())
	}

	// add dust --dry-run --json succeeds.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tool", "add", "dust", "--dry-run", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("tool add dust --dry-run rc=%d stderr=%s", rc, errBuf.String())
	}
	var mut umbra.ToolMutationResult
	if err := json.Unmarshal(out.Bytes(), &mut); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if !mut.DryRun || len(mut.Installed) != 1 || mut.Installed[0] != "dust" {
		t.Fatalf("unexpected mutation result: %+v", mut)
	}

	// remove dust --dry-run succeeds.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"tool", "remove", "dust", "--dry-run", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("tool remove dust --dry-run rc=%d stderr=%s", rc, errBuf.String())
	}
}

func TestCLICleanPrunesOldLogsAndPreservesActiveBackups(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")

	logDir := filepath.Join(state, "setup")
	backupDir := filepath.Join(state, "backups")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		p := filepath.Join(logDir, fmt.Sprintf("2026-01-0%d.log", i+1))
		if err := os.WriteFile(p, []byte("log"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	activeBak := filepath.Join(backupDir, "active.bak.1")
	staleBak := filepath.Join(backupDir, "stale.bak.1")
	if err := os.WriteFile(activeBak, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staleBak, []byte("drop"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := deploy.State{
		Version: 2,
		Entries: map[string]deploy.Entry{
			"starship": {ID: "starship", BackupPath: activeBak},
		},
	}
	if err := deploy.SaveState(state, st); err != nil {
		t.Fatal(err)
	}

	factory := factoryFor(testProbe{goos: "linux", goarch: "amd64"})

	// Dry-run removes nothing on disk.
	var out, errBuf bytes.Buffer
	if rc := run([]string{"clean", "--dry-run", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("clean --dry-run rc=%d stderr=%s", rc, errBuf.String())
	}
	var dryRes umbra.CleanResult
	if err := json.Unmarshal(out.Bytes(), &dryRes); err != nil {
		t.Fatal(err)
	}
	if len(dryRes.LogsRemoved) != 2 || len(dryRes.BackupsRemoved) != 1 {
		t.Fatalf("unexpected dry-run clean result: %+v", dryRes)
	}
	if _, err := os.Stat(staleBak); err != nil {
		t.Fatalf("dry-run deleted stale backup")
	}

	// Real clean deletes 2 oldest logs + stale backup, keeping 5 logs + active backup.
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"clean", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("clean rc=%d stderr=%s", rc, errBuf.String())
	}
	if _, err := os.Stat(activeBak); err != nil {
		t.Fatalf("active backup referenced by state.json was deleted: %v", err)
	}
	if _, err := os.Stat(staleBak); !os.IsNotExist(err) {
		t.Fatalf("stale backup was not deleted")
	}
	logsLeft, _ := os.ReadDir(logDir)
	if len(logsLeft) != 5 {
		t.Fatalf("expected 5 newest logs retained, found %d", len(logsLeft))
	}
}

func TestCLIUpdateToolsDryRunAndSelfUpdateChecksumVerification(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	state := filepath.Join(tmp, "state")
	factory := func(opts runtime.Options) (umbra.Engine, error) {
		opts.Probe = testProbe{
			goos:   "linux",
			goarch: "amd64",
			files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
			bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
		}
		return runtime.NewEngine(opts)
	}

	// Tools dry-run defaults to locked mode, --latest switches to latest mode.
	var out, errBuf bytes.Buffer
	if rc := run([]string{"update", "--tools", "--dry-run", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("update --tools --dry-run rc=%d stderr=%s", rc, errBuf.String())
	}
	var resp struct {
		Tools umbra.UpdateToolsResult `json:"tools"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Tools.Mode != "locked" || !resp.Tools.DryRun {
		t.Fatalf("unexpected tools update result: %+v", resp.Tools)
	}

	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"update", "--tools", "--latest", "--dry-run", "--json", "--home-dir", home, "--state-dir", state}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("update --tools --latest --dry-run rc=%d stderr=%s", rc, errBuf.String())
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Tools.Mode != "latest" {
		t.Fatalf("expected latest mode, got %q", resp.Tools.Mode)
	}

	// Hermetic self-update test via UMBRA_RELEASE_URL.
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	newBin := []byte("#!/bin/sh\necho upgraded\n")
	_ = tw.WriteHeader(&tar.Header{Name: "umbra", Mode: 0o755, Size: int64(len(newBin)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(newBin)
	_ = tw.Close()
	_ = zw.Close()
	tgz := buf.Bytes()

	archiveName := fmt.Sprintf("umbra_%s_%s.tar.gz", goruntime.GOOS, goruntime.GOARCH)
	goodSum := sha256Hex(tgz)
	currentSum := goodSum
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v9.9.9/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", currentSum, archiveName)
		case "/v9.9.9/" + archiveName:
			_, _ = w.Write(tgz)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	fakeExe := filepath.Join(tmp, "umbra")
	if err := os.WriteFile(fakeExe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	origExe := executable
	executable = func() (string, error) { return fakeExe, nil }
	defer func() { executable = origExe }()

	// Bad checksum refuses to overwrite binary.
	currentSum = strings.Repeat("0", 64)
	if _, err := performSelfUpdate(context.Background(), false, false, srv.URL+"/v9.9.9"); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
	if got, _ := os.ReadFile(fakeExe); string(got) != "old" {
		t.Fatalf("binary was modified on checksum mismatch: %q", got)
	}

	// Valid checksum atomically swaps binary.
	currentSum = goodSum
	sr, err := performSelfUpdate(context.Background(), false, false, srv.URL+"/v9.9.9")
	if err != nil {
		t.Fatalf("performSelfUpdate: %v", err)
	}
	if !sr.Updated || !sr.Verified || sr.Latest != "v9.9.9" {
		t.Fatalf("unexpected self-update result: %+v", sr)
	}
	if got, _ := os.ReadFile(fakeExe); !bytes.Equal(got, newBin) {
		t.Fatalf("binary was not swapped: %q", got)
	}
}
