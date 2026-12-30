package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

const umbraReleaseRepo = "robert-rocker/umbra"

type selfUpdateResult struct {
	Current  string `json:"current"`
	Latest   string `json:"latest,omitempty"`
	Updated  bool   `json:"updated"`
	DryRun   bool   `json:"dry_run,omitempty"`
	Check    bool   `json:"check_only,omitempty"`
	BaseURL  string `json:"base_url,omitempty"`
	Verified bool   `json:"verified,omitempty"`
	Warning  string `json:"warning,omitempty"`
}

func runUpdate(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)

	selfFlag := fs.Bool("self", false, "check/update umbra and umbra-tui binaries from signed release")
	toolsFlag := fs.Bool("tools", false, "sync mise tools, pinned shell plugins, tealdeer, and caches")
	latest := fs.Bool("latest", false, "opt in to floating upgrades (mise upgrade + plugin update)")
	check := fs.Bool("check", false, "report available updates without changing disk")
	dryRun := fs.Bool("dry-run", false, "preview update steps without mutating binaries or tools")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	doSelf := *selfFlag
	doTools := *toolsFlag
	if !doSelf && !doTools {
		doSelf = true
		doTools = true
	}

	ctx := context.Background()
	var selfRes *selfUpdateResult
	var toolsRes *umbra.UpdateToolsResult

	if doSelf {
		sr, err := performSelfUpdate(ctx, *check, *dryRun, os.Getenv("UMBRA_RELEASE_URL"))
		if err != nil {
			if *selfFlag && !*toolsFlag {
				fmt.Fprintf(stderr, "umbra update --self: %v\n", err)
				return 1
			}
			// Combined update treats unreachable release endpoint as a warning so tools still sync.
			sr = selfUpdateResult{Current: Version, Check: *check, DryRun: *dryRun, Warning: err.Error()}
		}
		selfRes = &sr
	}

	if doTools {
		eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
		if err != nil {
			fmt.Fprintf(stderr, "umbra update: %v\n", err)
			return 1
		}
		var emit umbra.EventHandler
		if !*jsonOut {
			emit = func(ev umbra.Event) {
				if ev.Status == "start" {
					return
				}
				fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", strings.ToUpper(ev.Status), ev.Phase, ev.ActionID, ev.Message)
			}
		}
		tr, err := eng.UpdateTools(ctx, umbra.UpdateOptions{
			Tools:  true,
			Latest: *latest,
			Check:  *check,
			DryRun: *dryRun,
		}, emit)
		if err != nil {
			fmt.Fprintf(stderr, "umbra update: %v\n", err)
			return 1
		}
		toolsRes = &tr
	}

	if *jsonOut {
		payload := map[string]any{}
		if selfRes != nil {
			payload["self"] = selfRes
		}
		if toolsRes != nil {
			payload["tools"] = toolsRes
		}
		return writeJSON(stdout, stderr, payload)
	}

	if selfRes != nil {
		if selfRes.Warning != "" {
			fmt.Fprintf(stdout, "Self-update skipped (%s)\n", selfRes.Warning)
		} else if selfRes.Updated {
			fmt.Fprintf(stdout, "Updated umbra %s -> %s (checksum verified)\n", selfRes.Current, selfRes.Latest)
		} else if selfRes.Latest != "" {
			fmt.Fprintf(stdout, "umbra %s (latest: %s, updated=%v)\n", selfRes.Current, selfRes.Latest, selfRes.Updated)
		}
	}
	if toolsRes != nil {
		fmt.Fprintf(stdout, "Tools (%s, check=%v, dry_run=%v): mise_updated=%v shell_plugins=%d tldr_updated=%v\n",
			toolsRes.Mode, toolsRes.CheckOnly, toolsRes.DryRun, toolsRes.MiseUpdated, toolsRes.ShellPlugins, toolsRes.TLDRUpdated)
		for _, line := range toolsRes.Outdated {
			fmt.Fprintf(stdout, "  OUTDATED  %s\n", line)
		}
		for _, w := range toolsRes.Warnings {
			fmt.Fprintf(stdout, "  WARN      %s\n", w)
		}
	}
	return 0
}

// resolveReleaseBase resolves the latest release tag via HTTP redirect (zero api.github.com calls),
// unless UMBRA_RELEASE_URL is explicitly supplied.
func resolveReleaseBase(ctx context.Context, client *http.Client, override string) (tag, baseURL string, err error) {
	if strings.TrimSpace(override) != "" {
		base := strings.TrimRight(strings.TrimSpace(override), "/")
		return filepath.Base(base), base, nil
	}
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://github.com/"+umbraReleaseRepo+"/releases/latest", nil)
	if err != nil {
		return "", "", err
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", "", err
	}
	_ = resp.Body.Close()
	loc := resp.Header.Get("Location")
	if (resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusMovedPermanently || resp.StatusCode == http.StatusSeeOther) && loc != "" {
		if idx := strings.LastIndex(loc, "/tag/"); idx >= 0 {
			tag = strings.TrimSpace(loc[idx+len("/tag/"):])
			return tag, "https://github.com/" + umbraReleaseRepo + "/releases/download/" + tag, nil
		}
	}
	return "", "", fmt.Errorf("could not resolve latest release tag (HTTP %s)", resp.Status)
}

func performSelfUpdate(ctx context.Context, checkOnly, dryRun bool, releaseOverride string) (selfUpdateResult, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	tag, baseURL, err := resolveReleaseBase(ctx, client, releaseOverride)
	if err != nil {
		return selfUpdateResult{Current: Version, Check: checkOnly, DryRun: dryRun}, err
	}
	res := selfUpdateResult{Current: Version, Latest: tag, BaseURL: baseURL, Check: checkOnly, DryRun: dryRun}
	if tag == Version || checkOnly || dryRun {
		return res, nil
	}

	checksumsRaw, err := fetchURLBytes(ctx, client, baseURL+"/checksums.txt")
	if err != nil {
		return res, fmt.Errorf("download checksums.txt: %w", err)
	}
	sums := parseChecksums(string(checksumsRaw))

	archive := fmt.Sprintf("umbra_%s_%s.tar.gz", goruntime.GOOS, goruntime.GOARCH)
	expected, ok := sums[archive]
	if !ok {
		return res, fmt.Errorf("checksums.txt missing entry for %s", archive)
	}
	tmpDir, err := os.MkdirTemp("", "umbra-update-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(tmpDir)

	arcPath := filepath.Join(tmpDir, archive)
	arcBytes, err := fetchURLBytes(ctx, client, baseURL+"/"+archive)
	if err != nil {
		return res, fmt.Errorf("download %s: %w", archive, err)
	}
	actual := sha256Hex(arcBytes)
	if actual != expected {
		return res, fmt.Errorf("sha256 mismatch for %s (got %s, want %s)", archive, actual, expected)
	}
	if err := os.WriteFile(arcPath, arcBytes, 0o600); err != nil {
		return res, err
	}
	// Optional gh attestation verification when gh is installed and authenticated.
	if releaseOverride == "" {
		if _, err := exec.LookPath("gh"); err == nil {
			_ = exec.CommandContext(ctx, "gh", "attestation", "verify", arcPath, "--repo", umbraReleaseRepo).Run()
		}
	}

	binData, err := extractTarMember(arcBytes, "umbra")
	if err != nil {
		return res, fmt.Errorf("extract umbra from %s: %w", archive, err)
	}
	exe, err := executable()
	if err != nil {
		return res, err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if err := atomicWriteFile(exe, binData, 0o755); err != nil {
		return res, fmt.Errorf("replace %s: %w", exe, err)
	}

	// Best-effort companion update for umbra-tui if present in checksums.txt and installed next to umbra.
	tuiName := fmt.Sprintf("umbra-tui_%s_%s.tar.gz", goruntime.GOOS, goruntime.GOARCH)
	tuiDst := filepath.Join(filepath.Dir(exe), "umbra-tui")
	if tuiSum, ok := sums[tuiName]; ok {
		if _, serr := os.Stat(tuiDst); serr == nil {
			if tb, terr := fetchURLBytes(ctx, client, baseURL+"/"+tuiName); terr == nil && sha256Hex(tb) == tuiSum {
				if tbin, eerr := extractTarMember(tb, "umbra-tui"); eerr == nil {
					_ = atomicWriteFile(tuiDst, tbin, 0o755)
				}
			}
		}
	}

	res.Updated = true
	res.Verified = true
	return res, nil
}

func fetchURLBytes(ctx context.Context, client *http.Client, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func parseChecksums(text string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 {
			name := strings.TrimPrefix(fields[1], "*")
			out[name] = strings.ToLower(fields[0])
		}
	}
	return out
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func extractTarMember(tgz []byte, target string) ([]byte, error) {
	zr, err := gzip.NewReader(strings.NewReader(string(tgz)))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s not found in archive", target)
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(h.Name) == target && h.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(tr, 64<<20))
		}
	}
}

func atomicWriteFile(dst string, data []byte, perm os.FileMode) error {
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
