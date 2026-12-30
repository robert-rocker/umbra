package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/internal/winsys"
	"github.com/robert-rocker/umbra/internal/wsl"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// isWindows is the OS seam: on Windows `umbra setup` sets up WSL, then hands over to the distro.
var isWindows = func() bool { return goruntime.GOOS == "windows" }

// winExec runs a program (wsl.exe) as a child and returns its exit code: stdin is in, or
// umbra.exe's own when in is nil. It is a seam for tests.
var winExec = runChild

// wslRunner runs short non-interactive wsl.exe commands (user lookup, terminate). It is a seam for tests.
var wslRunner providers.Runner = providers.ExecRunner{}

func runChild(name string, args []string, in io.Reader, stdout, stderr io.Writer) (int, error) {
	c := exec.Command(name, args...)
	if in == nil {
		in = os.Stdin
	}
	c.Stdin, c.Stdout, c.Stderr = in, stdout, stderr
	if err := c.Run(); err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			return x.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}

const (
	// installScriptURL is the README's install.sh one-liner URL.
	installScriptURL = "https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh"
	// distroManifest is where --manifest is copied in the distro.
	distroManifest = "/root/umbra-manifest.json"
	// tuiRestartPending is umbra-tui's exit code when Windows must restart before setup goes on.
	tuiRestartPending = 10
	restartLine       = "Restart Windows; Umbra continues after you log in."
)

// windowsFamilies are the --distro values.
var windowsFamilies = []string{"ubuntu", "fedora", "arch", "powershell"}

// windowsOnlySetupFlags are refused off Windows; linuxOnlySetupFlags are refused on Windows.
var (
	windowsOnlySetupFlags = []string{"distro", "name", "no-terminal", pauseOnExitFlag}
	linuxOnlySetupFlags   = []string{"dry-run", "until", "mode", "events", "secrets-stdin", "from-windows", "distro-name", hiddenSetupFlag}
)

// windowsSetupFlags are the `umbra setup` flags the Windows flow reads.
type windowsSetupFlags struct {
	distro, name, manifest                  string
	theme                                   umbra.ThemeVariant
	prompt                                  umbra.PromptStyle
	resume, noTerminal, json, passwordStdin bool
	opts                                    runtime.Options
}

// windowsSetupResult is the --json object: the Windows report and the distro's exit code
// (null when Windows must restart first). The Linux report stays in the distro.
type windowsSetupResult struct {
	Windows   umbra.WindowsReport `json:"windows"`
	LinuxExit *int                `json:"linux_exit"`
}

// runWindowsSetup is `umbra setup` on Windows: the Windows phases (in umbra-tui with a
// terminal, unattended with --distro, --json or without one), then install.sh and
// `umbra setup` in the distro through wsl.exe, whose exit code it returns.
func runWindowsSetup(f windowsSetupFlags, stdout, stderr io.Writer, newEng engineFactory) int {
	if f.distro != "" && !slices.Contains(windowsFamilies, f.distro) {
		fmt.Fprintf(stderr, "umbra setup: --distro %q: must be ubuntu, fedora, arch or powershell\n", f.distro)
		return 2
	}
	assigns, err := handoffAssignments()
	if err != nil {
		fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		return 2
	}
	// The password is read before any wsl.exe call and only ever written to the handoff's stdin.
	var password string
	if f.passwordStdin {
		if password = readLine(stdin); password == "" {
			fmt.Fprintln(stderr, "umbra setup: --password-stdin read an empty password")
			return 2
		}
	}

	eng, err := newEng(f.opts)
	if err != nil {
		fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		return 1
	}

	// The manifest: --manifest, else on a resume the one saved before the restart (its path,
	// never the password, is in the Windows state).
	manifestPath := f.manifest
	if manifestPath != "" {
		if abs, err := filepath.Abs(manifestPath); err == nil {
			manifestPath = abs
		}
	} else if st, err := eng.WindowsState(); err == nil && st.ManifestPath != "" && (f.resume || st.Resuming) {
		if _, err := os.Stat(st.ManifestPath); err == nil {
			manifestPath = st.ManifestPath
		} else {
			fmt.Fprintf(stderr, "umbra setup: the manifest saved before the restart, %s, is gone: the setup in the distro goes on without it\n", st.ManifestPath)
		}
	}
	if f.passwordStdin && manifestPath == "" {
		fmt.Fprintln(stderr, "umbra setup: --password-stdin needs --manifest: the password goes into the distro with the manifest")
		return 2
	}
	var manifest []byte
	var setupManifest umbra.SetupManifest
	if manifestPath != "" {
		if setupManifest, err = setupfile.Load(manifestPath); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(stderr, "umbra setup: no manifest at %s\n", manifestPath)
			} else {
				fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			}
			return 2
		}
		raw, err := os.ReadFile(manifestPath)
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			return 2
		}
		manifest = raw
	}
	restart := func(rep umbra.WindowsReport) int {
		if f.json {
			fmt.Fprintln(stderr, restartLine)
			writeJSONLine(stdout, windowsSetupResult{Windows: rep})
			return 0
		}
		fmt.Fprintln(stdout, restartLine)
		return 0
	}
	notFinished := func() int {
		fmt.Fprintln(stderr, "umbra setup: Windows setup did not finish")
		return 1
	}

	var rep umbra.WindowsReport
	var distro string
	var theme umbra.ThemeVariant
	prompt := f.prompt
	// --json is for scripts: it never opens the TUI, even with a terminal.
	if f.distro == "" && !f.json && ttyAvailable() {
		// The TUI asks the questions and runs the Windows phases; the saved state says where it stopped.
		tui, ok := openTUI(lookPath, ttyAvailable)
		if !ok {
			fmt.Fprintf(stderr, "umbra setup: %s is not next to umbra.exe or on PATH: install it, or pass --distro\n", tuiName())
			return 2
		}
		argv := []string{"umbra-tui", "setup"}
		// The TUI saves the --manifest path with its answers, for the handoff after a restart.
		if f.manifest != "" {
			argv = append(argv, "--windows-manifest", manifestPath)
		}
		if f.resume {
			argv = append(argv, "--resume")
		}
		// --theme and --prompt preselect those screens; --no-terminal is not passed: the Terminal screen asks.
		if f.theme != "" {
			argv = append(argv, "--theme", string(f.theme))
		}
		if f.prompt != "" {
			argv = append(argv, "--prompt", string(f.prompt))
		}
		rc, err := execProgram(tui, argv)
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			return 1
		case rc == tuiRestartPending:
			return restart(umbra.WindowsReport{RestartNeeded: true})
		case rc != 0:
			return rc
		}
		st, err := eng.WindowsState()
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			return 1
		}
		if !st.Ready || st.Distro == "" {
			return notFinished()
		}
		distro, theme = st.Distro, st.Theme
		if st.Prompt != "" { // the TUI's answer, which --prompt only preselected
			prompt = st.Prompt
		}
		rep = umbra.WindowsReport{Distro: st.Distro}
	} else {
		theme = f.theme
		if f.distro == "" {
			// Unattended without --distro only continues a pending restart, with the saved answers.
			st, err := eng.WindowsState()
			if err != nil {
				fmt.Fprintf(stderr, "umbra setup: %v\n", err)
				return 1
			}
			if !f.resume && !st.Resuming {
				if f.json {
					fmt.Fprintln(stderr, "umbra setup: --json needs --distro (ubuntu, fedora or arch), or --resume after a restart: it never opens the TUI")
				} else {
					fmt.Fprintln(stderr, "umbra setup: --distro is required without a terminal")
				}
				return 2
			}
			if theme == "" {
				theme = st.Theme
			}
			if prompt == "" {
				prompt = st.Prompt
			}
		}
		if theme == "" {
			theme = umbra.ThemeUmbra
		}
		m := umbra.WindowsManifest{Family: f.distro, Theme: theme, Prompt: prompt, Terminal: !f.noTerminal, ManifestPath: manifestPath}
		if f.name != "" {
			m.DistroName = f.name
			m.DistroMode = "new"
		}
		var emit umbra.EventHandler
		if !f.json {
			emit = func(ev umbra.Event) {
				if ev.Status != "start" {
					fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", strings.ToUpper(ev.Status), ev.Phase, ev.ActionID, ev.Message)
				}
			}
		}
		rep, err = eng.WindowsSetup(m, emit)
		if err != nil {
			if f.json {
				writeJSONLine(stdout, windowsSetupResult{Windows: rep})
			}
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			return 1
		}
		if !f.json {
			if rep.Font != "" {
				line := "Terminal font: " + rep.Font
				if rep.FontReason != "" {
					line += " (" + rep.FontReason + ")"
				}
				fmt.Fprintf(stdout, "  %s\n", line)
			}
			for _, h := range rep.Hints {
				fmt.Fprintf(stdout, "  hint: %s\n", h)
			}
		}
		if rep.RestartNeeded {
			return restart(rep)
		}
		if rep.Distro == "" {
			return notFinished()
		}
		distro = rep.Distro
	}

	if distro == "powershell" {
		if f.json {
			writeJSONLine(stdout, windowsSetupResult{Windows: rep})
		}
		return 0
	}

	// A manifest that creates its user needs that user's password, which never survives a
	// restart: ask for it on the console (no echo), else say how to give it.
	passwordStdin := f.passwordStdin
	if manifest != nil && !passwordStdin && setupManifest.User != nil && setupManifest.User.Create {
		name := setupManifest.User.Name
		if ttyAvailable() && !f.json {
			pw, err := askPassword("Password for the new user " + name + " (not shown; used only if Umbra creates the user): ")
			if err != nil || pw == "" {
				fmt.Fprintf(stderr, "umbra setup: no password for the new user %s: run \"umbra setup --resume\" again\n", name)
				return 2
			}
			password, passwordStdin = pw, true
		} else {
			fmt.Fprintf(stderr, "umbra setup: the new user %s needs a password, and it is not kept across a restart: "+
				"if the setup in the distro stops at the user stage, run umbra setup again with --manifest and the password on stdin (--password-stdin)\n", name)
		}
	}

	script, err := handoffScript(assigns, theme, prompt, distro, manifest != nil, passwordStdin)
	if err != nil {
		fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		return 2
	}
	// With --json, stdout holds only the object: the distro's output goes to stderr.
	out := stdout
	if f.json {
		out = stderr
	}
	if manifest != nil {
		rc, err := winExec("wsl.exe", wsl.HandoffArgs(distro, "cat > "+distroManifest), bytes.NewReader(manifest), out, stderr)
		if err != nil || rc != 0 {
			fmt.Fprintf(stderr, "umbra setup: could not copy the manifest into %s (wsl.exe exited with code %d)\n", distro, rc)
			return 1
		}
	}
	var in io.Reader
	if passwordStdin {
		in = strings.NewReader(password + "\n")
	}
	rc, err := winExec("wsl.exe", wsl.HandoffArgs(distro, script), in, out, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "umbra setup: run wsl.exe: %v\n", err)
		return 1
	}
	if rc == 0 {
		ctx := context.Background()
		if !f.noTerminal {
			if user := resolveSetupUser(ctx, wslRunner, distro, setupManifest.User); user != "" {
				if lad := getenv("LOCALAPPDATA"); lad != "" {
					if uerr := winsys.UpdateFragmentUser(lad, distro, user); uerr != nil {
						fmt.Fprintf(stderr, "umbra setup: could not update Windows Terminal profile for %s: %v\n", distro, uerr)
					}
				}
			}
		}
		restartMsg := "Restart " + distro + " so your user and shell take effect"
		runtime.AppendRunLog(rep.LogPath, umbra.Event{Phase: "windows", ActionID: "distro_restart", Status: "start", Message: restartMsg})
		t0 := time.Now()
		termErr := wsl.Client{R: wslRunner}.Terminate(ctx, distro)
		secs := time.Since(t0).Seconds()
		if termErr != nil {
			rep.Phases = append(rep.Phases, umbra.WindowsPhase{Name: "distro_restart", Status: "fail", Seconds: secs, Message: termErr.Error()})
			runtime.AppendRunLog(rep.LogPath, umbra.Event{Phase: "windows", ActionID: "distro_restart", Status: "fail", Seconds: secs, Message: termErr.Error()})
			fmt.Fprintf(stderr, "umbra setup: could not restart %s: %v. Run \"wsl --terminate %s\" and reopen.\n", distro, termErr, distro)
		} else {
			rep.Phases = append(rep.Phases, umbra.WindowsPhase{Name: "distro_restart", Status: "ok", Seconds: secs, Message: restartMsg})
			runtime.AppendRunLog(rep.LogPath, umbra.Event{Phase: "windows", ActionID: "distro_restart", Status: "ok", Seconds: secs, Message: restartMsg})
			if !f.json {
				fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", "OK", "windows", "distro_restart", restartMsg)
			}
		}
	}
	if f.json {
		writeJSONLine(stdout, windowsSetupResult{Windows: rep, LinuxExit: &rc})
	}
	return rc
}

// resolveSetupUser returns the validated WSL user created/configured by setup: from the
// manifest when given, otherwise parsed from /etc/wsl.conf and confirmed with `id -un <user>`.
func resolveSetupUser(ctx context.Context, r providers.Runner, distro string, manifestUser *umbra.SetupUser) string {
	if manifestUser != nil && manifestUser.Name != "" {
		if sysuser.CheckName(manifestUser.Name) == nil {
			return manifestUser.Name
		}
		return ""
	}
	raw, err := r.Run(ctx, "wsl.exe", "-d", distro, "-u", "root", "--exec", "cat", "/etc/wsl.conf")
	if err != nil {
		return ""
	}
	user := wsl.ParseDefaultUser(raw)
	if user == "" || sysuser.CheckName(user) != nil {
		return ""
	}
	out, err := r.Run(ctx, "wsl.exe", "-d", distro, "--exec", "id", "-un", user)
	if err != nil {
		return ""
	}
	if trimmed := strings.TrimSpace(out); trimmed != "" && trimmed != user {
		return ""
	}
	return user
}

// handoffAssignments are the environment assignments install.sh gets: UMBRA_REPO and
// UMBRA_RELEASE_URL from the Windows environment, then UMBRA_VERSION pinned to this build
// (none for a dev build, which takes the latest release).
func handoffAssignments() ([]string, error) {
	var out []string
	add := func(name, v string) error {
		if err := shellQuotable(name, v); err != nil {
			return err
		}
		out = append(out, name+"='"+v+"'")
		return nil
	}
	for _, name := range []string{"UMBRA_REPO", "UMBRA_RELEASE_URL"} {
		if v := getenv(name); v != "" {
			if name == "UMBRA_RELEASE_URL" {
				v = toWSLReleaseURL(v)
			}
			if err := add(name, v); err != nil {
				return nil, err
			}
		}
	}
	if Version != "" && Version != "dev" && !strings.HasSuffix(Version, "-dev") {
		if err := add("UMBRA_VERSION", Version); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// bootstrapSh is the start of the handoff's POSIX sh: it installs what a bare distro image lacks
// and gets ready to fetch install.sh into $f. The terminal shows the setup's own frame at that
// moment, so no command writes to it: their output goes to a log, whose end is shown only when one
// fails, and `say` keeps one status line. No command reads the terminal either (/dev/null): the
// "Proceed with installation? [Y/n]" seen before is what pacman --noconfirm prints when it answers
// by itself. install.ps1 holds the same text ($BootstrapSh; TestInstallPS1HasTheSameBootstrap).
// One command's words are split on purpose: a double quote does not survive the trip (ADR 0042).
const bootstrapSh = `set -e;
log=$(mktemp /tmp/umbra-bootstrap.XXXXXX); f=$(mktemp /tmp/umbra-install.XXXXXX);
trap 'rm -f $f' EXIT;
say() { if [ -t 1 ]; then printf '\r\033[K  '; printf '%s ' $*; fi; };
fail() { rc=$?; if [ -t 1 ]; then printf '\r\033[K'; fi;
printf '%s\n' 'umbra: this distro could not be prepared. The end of the log:' >&2; tail -n 20 $log >&2;
printf 'The whole log is %s, in the distro.\n' $log >&2; exit $rc; };
quiet() { $* </dev/null >>$log 2>&1 || fail; };
lacks() { for c in curl sudo awk tar gzip bash; do command -v $c >/dev/null 2>&1 || return 0; done; return 1; };
pkgs='curl gawk tar gzip bash ca-certificates sudo';
if lacks; then say Installing what setup needs ...;
if command -v pacman >/dev/null 2>&1; then quiet pacman-key --init; quiet pacman-key --populate archlinux; quiet pacman -Sy --noconfirm --needed $pkgs;
elif command -v dnf >/dev/null 2>&1; then quiet dnf install -y $pkgs;
elif command -v apt-get >/dev/null 2>&1; then export DEBIAN_FRONTEND=noninteractive; quiet apt-get update; quiet apt-get install -y $pkgs; unset DEBIAN_FRONTEND; fi; fi;
say Fetching the Umbra installer ...;`

// handoffScript is the POSIX sh the distro runs as root: bootstrapSh, fetch install.sh, then run
// it with bash (it is a bash script: pipefail) and `setup`. Every value sits in single quotes and
// holds no quote; the script has no double quote.
func handoffScript(assigns []string, theme umbra.ThemeVariant, prompt umbra.PromptStyle, distroName string, manifest, passwordStdin bool) (string, error) {
	if err := shellQuotable("the theme", string(theme)); err != nil {
		return "", err
	}
	if prompt != "" {
		if err := shellQuotable("the prompt", string(prompt)); err != nil {
			return "", err
		}
	}
	if distroName != "" {
		if err := shellQuotable("the distro name", distroName); err != nil {
			return "", err
		}
	}
	var b strings.Builder
	b.WriteString(strings.ReplaceAll(bootstrapSh, "\n", " ") + " quiet curl -fsSL " + installScriptURL + " -o $f; rm -f $log; ")
	for _, a := range assigns {
		b.WriteString(a + " ")
	}
	b.WriteString("UMBRA_FROM_WINDOWS='1' ")
	if distroName != "" {
		b.WriteString("UMBRA_DISTRO_NAME='" + distroName + "' ")
	}
	b.WriteString("bash $f setup --theme '" + string(theme) + "'")
	if prompt != "" {
		b.WriteString(" --prompt '" + string(prompt) + "'")
	}
	if manifest {
		b.WriteString(" --manifest " + distroManifest)
	}
	if passwordStdin {
		b.WriteString(" --password-stdin")
	}
	return b.String(), nil
}

// toWSLReleaseURL translates a Windows drive path (e.g. C:\Users\...\release) or file:///C:/...
// URI into a WSL file:///mnt/c/... URI so curl inside WSL can verify and install a local release.
func toWSLReleaseURL(v string) string {
	s := strings.TrimSpace(v)
	if strings.HasPrefix(strings.ToLower(s), "file:///") && len(s) >= 10 && s[9] == ':' {
		drive := strings.ToLower(string(s[8]))
		rest := strings.ReplaceAll(strings.ReplaceAll(s[10:], `\`, "/"), " ", "%20")
		return "file:///mnt/" + drive + rest
	}
	if len(s) >= 3 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
		drive := strings.ToLower(string(s[0]))
		rest := strings.ReplaceAll(strings.ReplaceAll(s[2:], `\`, "/"), " ", "%20")
		return "file:///mnt/" + drive + rest
	}
	return s
}

// shellQuotable refuses a value that cannot sit in single quotes in a wsl.exe argument: a
// single quote ends the quoting, and Windows PowerShell 5.1 drops double quotes (ADR 0042).
func shellQuotable(name, v string) error {
	if strings.ContainsAny(v, `'"`) {
		return fmt.Errorf("%s cannot hold a quote (' or \"): Umbra cannot pass it into the distro", name)
	}
	return nil
}

// askPassword reads a password on the console without echoing it. It is a seam for tests.
var askPassword = readConsolePassword
