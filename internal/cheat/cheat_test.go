package cheat

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

type failRoundTripper struct{ called bool }

func (f *failRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	f.called = true
	return nil, errors.New("network must not be called offline")
}

func TestLoadSearchAndCustomMarkdownAndTLDR(t *testing.T) {
	home := t.TempDir()

	// Custom user cheatsheet.
	customDir := filepath.Join(home, ".config", "umbra", "cheats")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	customDoc := "## Deploy API\n> Ship the staging API container\n```sh\njust deploy staging\n```\n"
	if err := os.WriteFile(filepath.Join(customDir, "team.md"), []byte(customDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	// Local tealdeer cache page.
	tldrDir := filepath.Join(home, ".cache", "tealdeer", "tldr-pages", "pages", "common")
	if err := os.MkdirAll(tldrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tldrDoc := "# tar\n> Archiving utility.\n> More information: https://example.com.\n\n- Create an archive:\n\n`tar -cf target.tar file1`\n"
	if err := os.WriteFile(filepath.Join(tldrDir, "tar.md"), []byte(tldrDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	tools := []domain.ToolSpec{
		{ID: "fzf", Command: "fzf", MisePkg: "fzf", Component: "shell", Description: "Command-line fuzzy finder", WorkSafe: true},
	}
	curated := []byte(`{"entries":[{"id":"u-doc","title":"umbra doctor","category":"umbra","summary":"Check health","command":"umbra doctor"}]}`)

	entries, err := Load(curated, tools, home)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Fuzzy search ranks fzf top for "fz".
	got := Search(entries, "fz", umbra.CheatAll)
	if len(got) == 0 || got[0].Title != "fzf" {
		t.Fatalf("expected fzf first for query 'fz', got %+v", got)
	}

	// Category custom returns user markdown entry.
	custom := Search(entries, "", umbra.CheatCustom)
	if len(custom) != 1 || custom[0].Title != "Deploy API" || custom[0].Command != "just deploy staging" {
		t.Fatalf("unexpected custom entries: %+v", custom)
	}

	// Category tldr returns parsed tar page.
	tldr := Search(entries, "tar", umbra.CheatTLDR)
	if len(tldr) != 1 || tldr[0].Summary != "Archiving utility" || tldr[0].Command != "tar -cf target.tar file1" {
		t.Fatalf("unexpected tldr entries: %+v", tldr)
	}
}

func TestLookupOfflineNeverCallsNetworkAndOnlineUsesCheatSh(t *testing.T) {
	entries := []umbra.CheatEntry{
		{ID: "u-doc", Title: "umbra doctor", Category: umbra.CheatUmbra, Summary: "Check health", Command: "umbra doctor"},
	}

	rt := &failRoundTripper{}
	client := &http.Client{Transport: rt}

	// Offline hit returns entry without hitting network.
	got, err := Lookup(context.Background(), entries, "doctor", false, nil, client, "https://cheat.sh")
	if err != nil || got.Command != "umbra doctor" {
		t.Fatalf("offline lookup hit failed: %+v, err=%v", got, err)
	}
	if rt.called {
		t.Fatal("network was called during offline lookup hit")
	}

	// Offline miss returns error without hitting network.
	if _, err := Lookup(context.Background(), entries, "nonexistent-xyz", false, nil, client, "https://cheat.sh"); err == nil {
		t.Fatal("expected error for offline miss")
	}
	if rt.called {
		t.Fatal("network was called during offline lookup miss")
	}

	// Online lookup hits configured baseURL with User-Agent: curl/umbra.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tar" || r.URL.RawQuery != "T" {
			t.Errorf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("User-Agent") != "curl/umbra" {
			t.Errorf("unexpected User-Agent %q", r.Header.Get("User-Agent"))
		}
		_, _ = w.Write([]byte("# tar cheat sheet\ntar -xzf file.tar.gz\n"))
	}))
	defer srv.Close()

	online, err := Lookup(context.Background(), entries, "tar", true, nil, srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("online lookup failed: %v", err)
	}
	if online.Category != umbra.CheatOnline || online.Source != "cheat.sh" || !strings.Contains(online.Body, "tar -xzf") {
		t.Fatalf("unexpected online entry: %+v", online)
	}
}
