// Package providers adapts Umbra's declarative package and tool actions to
// mise (Layer A, universal across all OSes) and thin native OS package managers
// (Layer B: apt, pacman, dnf, brew, winget).
package providers

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Runner abstracts external command invocation so providers are 100% unit-testable.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
	LookPath(cmd string) bool
}

// InputRunner is a Runner that can also feed a command's standard input (a password for
// `sudo -S` or `chpasswd`, a token for a secrets file).
type InputRunner interface {
	Runner
	// RunInput runs the command with stdin. Its error text holds the command and its output,
	// never stdin.
	RunInput(ctx context.Context, stdin string, name string, args ...string) (string, error)
}

// StreamRunner is a Runner that hands a command's standard output over a line at a time, as
// it comes (a child `umbra setup --events`).
type StreamRunner interface {
	// RunStream runs the command with stdin, calls onLine with each line of its stdout (without
	// the line ending) as it is printed, and returns when the command has exited. Its error
	// text holds the command and its stderr, never stdin.
	RunStream(ctx context.Context, stdin string, onLine func(line string), name string, args ...string) error
}

// StdoutRunner is a Runner that can return a command's standard output alone (the output is
// content, so stderr's warnings must not be mixed into it).
type StdoutRunner interface {
	// RunStdout returns stdout. Its error text holds the command and its stderr, never stdout.
	RunStdout(ctx context.Context, name string, args ...string) (string, error)
}

// RunStdout runs name through r and returns its stdout alone when r can; otherwise the
// runner's combined output.
func RunStdout(r Runner, ctx context.Context, name string, args ...string) (string, error) {
	if sr, ok := r.(StdoutRunner); ok {
		return sr.RunStdout(ctx, name, args...)
	}
	return r.Run(ctx, name, args...)
}

// RunInput runs name with stdin through r, which must be an InputRunner.
func RunInput(r Runner, ctx context.Context, stdin, name string, args ...string) (string, error) {
	ir, ok := r.(InputRunner)
	if !ok {
		return "", errors.New("runner cannot take input")
	}
	return ir.RunInput(ctx, stdin, name, args...)
}

// RootRunner is a Runner that has its own way to run a command as root, such as one that holds
// the sudo password (sudo.Session.Commands).
type RootRunner interface {
	RunRoot(ctx context.Context, name string, args ...string) (string, error)
}

// RunRoot runs name as root for a process that is not root: through r when it is a RootRunner,
// else with sudo's cached credentials or a NOPASSWD rule. sudo always gets -n: without it, it
// opens /dev/tty itself and asks over whatever the terminal shows.
func RunRoot(r Runner, ctx context.Context, name string, args ...string) (string, error) {
	if rr, ok := r.(RootRunner); ok {
		return rr.RunRoot(ctx, name, args...)
	}
	return r.Run(ctx, "sudo", append([]string{"-n", name}, args...)...)
}

// ExecRunner executes real OS commands.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (ExecRunner) RunStdout(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func (ExecRunner) RunInput(ctx context.Context, stdin string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	stopGently(cmd)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (ExecRunner) RunStream(ctx context.Context, stdin string, onLine func(string), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	stopGently(cmd)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	// A grandchild that outlives the cancel can hold the pipe: after the delay, stop reading.
	fin := make(chan struct{})
	defer close(fin)
	go func() {
		select {
		case <-ctx.Done():
			select {
			case <-time.After(stopDelay):
				_ = out.Close()
			case <-fin:
			}
		case <-fin:
		}
	}()
	// ReadString, not a Scanner: a report line has no length limit.
	rd := bufio.NewReader(out)
	for {
		line, rerr := rd.ReadString('\n')
		if line != "" {
			onLine(strings.TrimRight(line, "\r\n"))
		}
		if rerr != nil {
			break
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (ExecRunner) LookPath(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

// Provider executes install actions for one package/tool manager.
type Provider interface {
	Name() string
	Available(r Runner) bool
	Install(ctx context.Context, r Runner, env umbra.Environment, target string) error
}

// Registry returns all built-in Umbra package and tool providers keyed by name. lock is
// Umbra's embedded mise.lock (nil or empty: every tool resolves its version online).
func Registry(lock *MiseLock) map[string]Provider {
	list := []Provider{
		MiseProvider{Lock: lock},
		AptProvider{},
		PacmanProvider{},
		DnfProvider{},
		BrewProvider{},
		WingetProvider{},
	}
	out := make(map[string]Provider, len(list))
	for _, p := range list {
		out[p.Name()] = p
	}
	return out
}

// MiseProvider manages universal Layer A CLI/dev tools across Linux, WSL, macOS, and Windows.
// A tool in Lock installs with `mise install --locked` (ADR 0060): no GitHub API, and every
// artifact is checked against the lock's checksum. Others use `mise use --global`.
type MiseProvider struct {
	Lock   *MiseLock
	Getenv func(string) string // nil: os.Getenv
}

func (MiseProvider) Name() string            { return "mise" }
func (MiseProvider) Available(r Runner) bool { return r.LookPath("mise") }

func (p MiseProvider) Install(ctx context.Context, r Runner, env umbra.Environment, target string) error {
	mise := p.bin(r, env)
	if target == "mise" {
		if mise != "mise" || r.LookPath("mise") {
			return nil
		}
		switch env.OS {
		case umbra.OSWindows:
			_, err := r.Run(ctx, "winget", "install", "--id", "jdx.mise", "--exact", "--silent",
				"--accept-package-agreements", "--accept-source-agreements")
			return err
		case umbra.OSDarwin:
			_, err := r.Run(ctx, "brew", "install", "mise")
			return err
		default:
			// Downloaded to a file first: `curl | sh` would report success when the download fails.
			// tar.gz, not mise.run's default: on Fedora a dnf install can leave the zstd CLI older
			// than its libzstd, and mise.run picks .tar.zst whenever a zstd command exists.
			_, err := r.Run(ctx, "sh", "-c", `f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://mise.run -o "$f" && MISE_INSTALL_EXT=tar.gz sh "$f"`)
			return err
		}
	}
	name, request := MiseTarget(target)
	if dir := p.globalConfigDir(env); dir != "" && p.Lock != nil && p.Lock.Has(name) {
		err := p.installLocked(ctx, r, mise, dir, name, request)
		if !errors.Is(err, errLockFormat) {
			return err
		}
	}
	_, err := r.Run(ctx, mise, "use", "--global", target)
	return err
}

// Uninstall drops a tool from the global mise config (`mise unuse --global`), which also removes
// its install when nothing else uses it. id is the tool's mise name, without a version.
func (p MiseProvider) Uninstall(ctx context.Context, r Runner, env umbra.Environment, id string) error {
	_, err := r.Run(ctx, p.bin(r, env), "unuse", "--global", id)
	return err
}

// Declared reports whether the global mise config may hold the tool. Every doubt falls toward
// declared: the tool counts as absent only when config.toml exists, is readable and its text does
// not contain the name at all (quoted or not, in any table or dotted key; a commented-out entry
// still counts). known is false when the config cannot be told (MISE_GLOBAL_CONFIG_FILE, no
// home, an unreadable file); a missing config.toml is known: nothing is declared.
func (p MiseProvider) Declared(env umbra.Environment, name string) (declared, known bool) {
	dir := p.globalConfigDir(env)
	if dir == "" {
		return false, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, true
	}
	if err != nil {
		return false, false
	}
	return strings.Contains(string(raw), name), true
}

// bin is the mise to run: the one on the PATH, else the one mise.run installed in
// ~/.local/bin, which the running umbra's PATH may not have yet.
func (p MiseProvider) bin(r Runner, env umbra.Environment) string {
	if r.LookPath("mise") || env.HomeDir == "" {
		return "mise"
	}
	local := filepath.Join(env.HomeDir, ".local", "bin", "mise")
	if fi, err := os.Stat(local); err == nil && !fi.IsDir() {
		return local
	}
	return "mise"
}

var errLockFormat = errors.New("global mise.lock has another format")

// installLocked declares the tool in the global config, copies Umbra's lock entries for it
// into the global lockfile (keeping every other entry), and installs it from those entries.
func (p MiseProvider) installLocked(ctx context.Context, r Runner, mise, dir, name, request string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// `mise config set --global` refuses to create the global config (mise 2026.12), so an
	// empty one is created first.
	cfg := filepath.Join(dir, "config.toml")
	if _, err := os.Stat(cfg); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(cfg, nil, 0o644); err != nil {
			return err
		}
	}
	lockPath := filepath.Join(dir, "mise.lock")
	cur, err := os.ReadFile(lockPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	merged, err := MergeMiseLock(cur, p.Lock, name)
	if err != nil {
		return fmt.Errorf("%w: %v", errLockFormat, err)
	}
	if _, err := r.Run(ctx, mise, "config", "set", "--global", "tools."+tomlKey(name), request); err != nil {
		return err
	}
	tmp := lockPath + ".umbra-tmp"
	if err := os.WriteFile(tmp, merged, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, lockPath); err != nil {
		return err
	}
	if err := writeSidecars(dir, p.Lock.Sidecars(name)); err != nil {
		return err
	}
	_, err = r.Run(ctx, mise, "install", "--locked", name)
	return err
}

// writeSidecars replaces each directory the files live in (".mise/locks/<tool>/<version>")
// with the files, so a stale file of an earlier deploy cannot stay; other directories are
// left alone.
func writeSidecars(dir string, files map[string][]byte) error {
	// Defence in depth (LoadMiseLock already checks the paths): every directory replaced must lie
	// inside <dir>/.mise/locks, so a bad path can never remove the global config beside it.
	locks := filepath.Join(dir, filepath.FromSlash(sidecarRoot))
	for rel := range files {
		d := filepath.Join(dir, filepath.FromSlash(path.Dir(rel)))
		r, err := filepath.Rel(locks, d)
		if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
			return fmt.Errorf("sidecar %q is not inside %s", rel, sidecarRoot)
		}
	}
	removed := map[string]bool{}
	for rel := range files {
		d := filepath.Join(dir, filepath.FromSlash(path.Dir(rel)))
		if !removed[d] {
			removed[d] = true
			if err := os.RemoveAll(d); err != nil {
				return err
			}
		}
	}
	for rel, data := range files {
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// globalConfigDir is where mise keeps the global config and its lockfile: MISE_CONFIG_DIR,
// else $XDG_CONFIG_HOME/mise, else ~/.config/mise (Windows too). "" when MISE_GLOBAL_CONFIG_FILE
// points mise at one file: its lockfile is not Umbra's to place.
func (p MiseProvider) globalConfigDir(env umbra.Environment) string {
	getenv := p.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if strings.TrimSpace(getenv("MISE_GLOBAL_CONFIG_FILE")) != "" {
		return ""
	}
	if d := strings.TrimSpace(getenv("MISE_CONFIG_DIR")); d != "" {
		return d
	}
	if d := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); d != "" {
		return filepath.Join(d, "mise")
	}
	if env.HomeDir == "" {
		return ""
	}
	return filepath.Join(env.HomeDir, ".config", "mise")
}

// MiseTarget splits a tools.json mise_pkg ("node@lts", "ripgrep", "npm:opencode-ai",
// "npm:@github/copilot") into the tool name and the version request mise.toml makes ("latest"
// when none is given). An @ that opens an npm scope is part of the name, not a version.
func MiseTarget(target string) (name, request string) {
	i := strings.LastIndex(target, "@")
	if i > 0 && i > strings.LastIndex(target, "/") && target[i-1] != ':' {
		return target[:i], target[i+1:]
	}
	return target, "latest"
}

// tomlKey quotes a tool name that is not a bare TOML key ("npm:opencode-ai").
func tomlKey(name string) string {
	for _, c := range name {
		if !(c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return `"` + name + `"`
		}
	}
	return name
}

// Who runs Umbra and where the package indexes live; tests replace them.
var (
	geteuid       = os.Geteuid
	aptListsDir   = "/var/lib/apt/lists"
	pacmanSyncDir = "/var/lib/pacman/sync"
)

// asRoot runs a package manager command through sudo, or directly when Umbra already runs as
// root: a fresh container or WSL distro starts as root, often with no sudo installed.
func asRoot(ctx context.Context, r Runner, name string, args ...string) error {
	if geteuid() == 0 {
		_, err := r.Run(ctx, name, args...)
		return err
	}
	_, err := RunRoot(r, ctx, name, args...)
	return err
}

// emptyIndex reports whether a package index directory has no file ending in suffix: a fresh
// image, whose package manager knows no packages until it is refreshed.
func emptyIndex(dir, suffix string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), suffix) {
			return false
		}
	}
	return true
}

// AptProvider installs Layer B primitives on Ubuntu/Debian.
type AptProvider struct{}

func (AptProvider) Name() string            { return "apt" }
func (AptProvider) Available(r Runner) bool { return r.LookPath("apt-get") }
func (AptProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	if emptyIndex(aptListsDir, "_Packages") {
		if err := asRoot(ctx, r, "apt-get", "update"); err != nil {
			return err
		}
	}
	return asRoot(ctx, r, "apt-get", "install", "-y", "--no-install-recommends", target)
}

// PacmanProvider installs Layer B primitives on Arch and Omarchy.
type PacmanProvider struct{}

func (PacmanProvider) Name() string            { return "pacman" }
func (PacmanProvider) Available(r Runner) bool { return r.LookPath("pacman") }
func (PacmanProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	// A fresh image has no sync databases. Arch supports no partial upgrades, so the first
	// refresh is a full one; a system that has them (Omarchy) is never upgraded by Umbra.
	if emptyIndex(pacmanSyncDir, ".db") {
		if err := asRoot(ctx, r, "pacman", "-Syu", "--noconfirm"); err != nil {
			return err
		}
	}
	return asRoot(ctx, r, "pacman", "-S", "--needed", "--noconfirm", target)
}

// DnfProvider installs Layer B primitives on Fedora. dnf refreshes its own metadata.
type DnfProvider struct{}

func (DnfProvider) Name() string            { return "dnf" }
func (DnfProvider) Available(r Runner) bool { return r.LookPath("dnf") }
func (DnfProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	return asRoot(ctx, r, "dnf", "install", "-y", target)
}

// BrewProvider installs Layer B primitives on macOS.
type BrewProvider struct{}

func (BrewProvider) Name() string            { return "brew" }
func (BrewProvider) Available(r Runner) bool { return r.LookPath("brew") }
func (BrewProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	if strings.HasPrefix(target, "--cask ") {
		pkg := strings.TrimSpace(strings.TrimPrefix(target, "--cask "))
		_, err := r.Run(ctx, "brew", "install", "--cask", pkg)
		return err
	}
	_, err := r.Run(ctx, "brew", "install", target)
	return err
}

// WingetProvider installs Layer B primitives on Windows 11.
type WingetProvider struct{}

func (WingetProvider) Name() string            { return "winget" }
func (WingetProvider) Available(r Runner) bool { return r.LookPath("winget") }
func (WingetProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	_, err := r.Run(ctx, "winget", "install", "--id", target, "--exact", "--silent",
		"--accept-package-agreements", "--accept-source-agreements")
	return err
}

// DeclaredKey reports whether the global mise config declares exactly this tool name as a key of
// its [tools] table: bare or quoted (`fd = ...`, `"fd" = ...`, `tools.fd = ...`, `[tools.fd]`).
// Unlike Declared it is no substring match ("aqua:neovim/neovim" does not declare "neovim") and a
// commented-out line does not count. known is as for Declared.
func (p MiseProvider) DeclaredKey(env umbra.Environment, name string) (declared, known bool) {
	dir := p.globalConfigDir(env)
	if dir == "" {
		return false, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, true
	}
	if err != nil {
		return false, false
	}
	unquote := func(k string) string {
		k = strings.TrimSpace(k)
		if len(k) >= 2 && (k[0] == '"' && k[len(k)-1] == '"' || k[0] == '\'' && k[len(k)-1] == '\'') {
			return k[1 : len(k)-1]
		}
		return k
	}
	inTools := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			hdr := strings.TrimSpace(strings.Trim(line[:strings.Index(line+"#", "#")], " \t"))
			hdr = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(hdr, "["), "]"))
			if hdr == "tools" {
				inTools = true
				continue
			}
			inTools = false
			if rest, ok := strings.CutPrefix(hdr, "tools."); ok && unquote(rest) == name {
				return true, true
			}
			continue
		}
		k, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if inTools && unquote(k) == name {
			return true, true
		}
		if rest, ok := strings.CutPrefix(k, "tools."); ok && !inTools && unquote(rest) == name {
			return true, true
		}
	}
	return false, true
}
