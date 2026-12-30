package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/internal/winsys"
	"github.com/robert-rocker/umbra/internal/wsl"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// The Windows phases, in order (setup v2, flow C). They are measured and reported, never part
// of the install clock.
const (
	phaseWSLEnable     = "wsl_enable"
	phaseDistroInstall = "distro_install"
	phaseTerminal      = "terminal"

	windowsStateFile = "windows-setup.json"
)

var (
	errNotWindows  = errors.New("not Windows")
	errWSLStillOff = errors.New(`WSL is still off after the restart: run "wsl --install --no-distribution" in an administrator PowerShell, then "umbra setup --resume"`)
)

// windowsFamilies are the Windows targets on offer, in the order the screens show them.
var windowsFamilies = []struct {
	family wsl.Family
	label  string
}{
	{"ubuntu", "Ubuntu LTS"},
	{"fedora", "Fedora"},
	{"arch", "Arch Linux"},
	{"powershell", "PowerShell 7"},
}

// windowsSaved is <state dir>/windows-setup.json: the answers, the phases done, the distro and
// whether a restart is pending. It never holds a secret.
type windowsSaved struct {
	Manifest       umbra.WindowsManifest `json:"manifest"`
	Phases         []umbra.WindowsPhase  `json:"phases"`
	PendingRestart bool                  `json:"pending_restart"`
	Distro         string                `json:"distro"`
}

// isWindows is the seam the Windows phases check: the probe's GOOS, which tests set.
func (e *engine) isWindows() bool { return e.probe.GOOS() == "windows" }

func (e *engine) windowsStatePath() string {
	return filepath.Join(e.detectEnv().StateDir, windowsStateFile)
}

func loadWindowsSaved(path string) (windowsSaved, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return windowsSaved{}, false, nil
	}
	if err != nil {
		return windowsSaved{}, false, fmt.Errorf("read the Windows setup state: %w", err)
	}
	var s windowsSaved
	if err := json.Unmarshal(raw, &s); err != nil {
		return windowsSaved{}, false, fmt.Errorf("parse %s: %w", path, err)
	}
	return s, true, nil
}

// saveWindowsSaved writes the state atomically, as the setup report is written.
func saveWindowsSaved(path string, s windowsSaved) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create the state dir: %w", err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write the Windows setup state: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit the Windows setup state: %w", err)
	}
	return nil
}

// ready is true when the saved phases took the machine to a distro: the handoff is next.
func (s windowsSaved) ready() bool {
	if s.PendingRestart || s.Distro == "" {
		return false
	}
	terminal := !s.Manifest.Terminal
	for _, p := range s.Phases {
		if p.Name == phaseTerminal {
			terminal = true
		}
	}
	return terminal
}

func (e *engine) WindowsState() (umbra.WindowsState, error) {
	if !e.isWindows() {
		return umbra.WindowsState{}, errNotWindows
	}
	saved, _, err := loadWindowsSaved(e.windowsStatePath())
	if err != nil {
		return umbra.WindowsState{}, err
	}
	ctx := context.Background()
	c := wsl.Client{R: e.runner}
	st := umbra.WindowsState{
		WSLEnabled: c.Enabled(ctx),
		Theme:      themeOr(saved.Manifest.Theme),
		Prompt:     saved.Manifest.Prompt,
		Resuming:   saved.PendingRestart,
		Distro:     saved.Distro,
		Ready:      saved.ready(),

		ManifestPath: saved.Manifest.ManifestPath,
	}
	var online []wsl.Online
	var installed []wsl.Installed
	if st.WSLEnabled {
		if online, err = c.Online(ctx); err != nil {
			return umbra.WindowsState{}, fmt.Errorf("list the online distros: %w", err)
		}
		installed, _ = c.Installed(ctx) // no distro installed can be an error: none
		for _, in := range installed {
			st.AllInstalled = append(st.AllInstalled, in.Name)
		}
		st.WSLVersion = c.Version(ctx)
		st.SupportsNamedInstall = c.SupportsNameFlag(ctx)
	}
	for _, f := range windowsFamilies {
		opt := umbra.DistroOption{Family: string(f.family), Label: f.label}
		if f.family == "powershell" {
			opt.Existing = e.detectPowerShellExisting()
		} else {
			opt.Existing = wsl.AllExisting(f.family, installed)
			if name, _, ok := wsl.Pick(f.family, online, nil); ok {
				opt.Online = name
			}
		}
		st.Distros = append(st.Distros, opt)
	}
	return st, nil
}

// detectPowerShellExisting reports whether Umbra is already configured for PowerShell 7 on
// this Windows host (by checking the pwsh 7 $PROFILE for Umbra wiring or the Umbra PowerShell
// Windows Terminal fragment).
func (e *engine) detectPowerShellExisting() []string {
	home := e.detectEnv().HomeDir
	if home != "" {
		prof := filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
		if raw, err := os.ReadFile(prof); err == nil {
			low := strings.ToLower(string(raw))
			if strings.Contains(low, "umbra") || strings.Contains(low, "config\\powershell\\microsoft.powershell_profile.ps1") {
				return []string{"pwsh 7"}
			}
		}
	}
	if lad := strings.TrimSpace(e.probe.Getenv("LOCALAPPDATA")); lad != "" {
		frag := filepath.Join(lad, "Microsoft", "Windows Terminal", "Fragments", "Umbra", "umbra-powershell.json")
		if _, err := os.Stat(frag); err == nil {
			return []string{"pwsh 7"}
		}
	}
	return nil
}

func themeOr(v umbra.ThemeVariant) umbra.ThemeVariant {
	if v == "" {
		return umbra.ThemeUmbra
	}
	return v
}

func validFamily(f string) bool {
	for _, w := range windowsFamilies {
		if string(w.family) == f {
			return true
		}
	}
	return false
}

// windowsRun times and emits the phases of one WindowsSetup call.
type windowsRun struct {
	emit umbra.EventHandler
	rep  umbra.WindowsReport
}

func (w *windowsRun) event(ev umbra.Event) {
	if w.emit != nil {
		w.emit(ev)
	}
}

// phase runs fn as the named phase: a start event, then its outcome with the seconds it took.
func (w *windowsRun) phase(name, startMsg string, fn func() (status, msg string)) umbra.WindowsPhase {
	w.event(umbra.Event{Phase: "windows", ActionID: name, Status: "start", Message: startMsg})
	t0 := time.Now()
	status, msg := fn()
	p := umbra.WindowsPhase{Name: name, Status: status, Seconds: time.Since(t0).Seconds(), Message: msg}
	w.rep.Phases = append(w.rep.Phases, p)
	w.event(umbra.Event{Phase: "windows", ActionID: name, Status: status, Message: msg, Seconds: p.Seconds})
	return p
}

func (e *engine) WindowsSetup(m umbra.WindowsManifest, emit umbra.EventHandler) (umbra.WindowsReport, error) {
	if !e.isWindows() {
		return umbra.WindowsReport{}, errNotWindows
	}
	ctx := context.Background()
	path := e.windowsStatePath()
	saved, _, err := loadWindowsSaved(path)
	if err != nil {
		return umbra.WindowsReport{}, err
	}
	resume := saved.PendingRestart
	if resume && m.Family == "" {
		m = saved.Manifest // a resume with no answers continues with the saved ones
	}
	if resume && m.ManifestPath == "" {
		m.ManifestPath = saved.Manifest.ManifestPath // the handoff after the restart still needs it
	}
	m.Theme = themeOr(m.Theme)
	if _, err := umbra.ParseThemeVariant(string(m.Theme)); err != nil {
		return umbra.WindowsReport{}, err
	}
	if m.Prompt != "" { // empty stays empty: the distro then asks
		if _, err := umbra.ParsePromptStyle(string(m.Prompt)); err != nil {
			return umbra.WindowsReport{}, err
		}
	}
	if !validFamily(m.Family) {
		return umbra.WindowsReport{}, fmt.Errorf("invalid distro %q: must be ubuntu, fedora, arch or powershell", m.Family)
	}
	rl := openRunLog(e.detectEnv().StateDir)
	defer rl.Close()
	logEmit := func(ev umbra.Event) {
		rl.WriteEvent(ev)
		if emit != nil {
			emit(ev)
		}
	}
	run := &windowsRun{emit: logEmit, rep: umbra.WindowsReport{LogPath: rl.Path()}}
	c := wsl.Client{R: e.runner}
	save := func() error {
		return saveWindowsSaved(path, windowsSaved{Manifest: m, Phases: run.rep.Phases, PendingRestart: run.rep.RestartNeeded, Distro: run.rep.Distro})
	}

	if m.Family == "powershell" {
		return e.windowsPowerShellSetup(ctx, m, run, save)
	}

	if resume {
		if err := winsys.ClearRunOnce(ctx, e.runner); err != nil {
			return run.rep, err
		}
	}

	// wsl_enable: the only elevated step.
	var fatal error
	p := run.phase(phaseWSLEnable, "enabling WSL", func() (string, string) {
		if c.Enabled(ctx) {
			if resume {
				return "skipped", "enabled before the restart"
			}
			return "skipped", "already enabled"
		}
		if resume {
			fatal = errWSLStillOff
			return "fail", fatal.Error()
		}
		code, err := winsys.Elevate(ctx, e.runner, "wsl.exe", "--install", "--no-distribution")
		switch {
		case err != nil:
			fatal = fmt.Errorf("WSL was not enabled: %w", err)
			return "fail", fatal.Error()
		case code != 0:
			fatal = fmt.Errorf("WSL was not enabled: wsl.exe --install --no-distribution exited with code %d", code)
			return "fail", fatal.Error()
		}
		run.rep.RestartNeeded = true
		if err := winsys.RegisterRunOnce(ctx, e.runner, e.runOnceCommand()); err != nil {
			// WSL is on: the restart is still pending, only the automatic resume is missing.
			return "ok", "WSL is enabled, but Umbra could not register itself to continue after the restart (" +
				err.Error() + "): restart Windows, then run \"umbra setup --resume\" yourself"
		}
		return "ok", "WSL is enabled: restart Windows; Umbra continues after you sign in"
	})
	if fatal != nil {
		if p.Status == "fail" && errors.Is(fatal, winsys.ErrDeclined) {
			if err := save(); err != nil { // the answers are kept; nothing is pending
				return run.rep, err
			}
		}
		return run.rep, fatal
	}
	if run.rep.RestartNeeded {
		return run.rep, save()
	}

	// distro_install: install into an existing distro, or create a named copy when requested.
	run.phase(phaseDistroInstall, "installing the distro", func() (string, string) {
		installed, _ := c.Installed(ctx) // no distro installed can be an error: none
		online, onlineErr := c.Online(ctx)
		switch m.DistroMode {
		case "new":
			onlineName, _, ok := wsl.Pick(wsl.Family(m.Family), online, nil)
			if !ok {
				if onlineErr != nil {
					fatal = fmt.Errorf("list the online distros: %w", onlineErr)
				} else {
					fatal = fmt.Errorf("no %s distro is offered by wsl.exe --list --online", m.Family)
				}
				return "fail", fatal.Error()
			}
			target := strings.TrimSpace(m.DistroName)
			if target == "" {
				target = onlineName
			}
			run.rep.Distro = target
			var err error
			if target != onlineName {
				err = c.InstallNamed(ctx, onlineName, target)
			} else {
				err = c.Install(ctx, onlineName)
			}
			if err != nil {
				fatal = fmt.Errorf("install %s: %w", target, err)
				return "fail", fatal.Error()
			}
			return "ok", target + " installed"
		case "into":
			if target := strings.TrimSpace(m.DistroName); target != "" {
				for _, in := range installed {
					if strings.EqualFold(in.Name, target) {
						run.rep.Distro = in.Name
						return "skipped", "already installed"
					}
				}
			}
		}
		name, existing, ok := wsl.Pick(wsl.Family(m.Family), online, installed)
		switch {
		case !ok && onlineErr != nil:
			fatal = fmt.Errorf("list the online distros: %w", onlineErr)
			return "fail", fatal.Error()
		case !ok:
			fatal = fmt.Errorf("no %s distro is offered by wsl.exe --list --online", m.Family)
			return "fail", fatal.Error()
		}
		if existing {
			run.rep.Distro = name
			return "skipped", "already installed"
		}
		if target := strings.TrimSpace(m.DistroName); target != "" && target != name {
			run.rep.Distro = target
			if err := c.InstallNamed(ctx, name, target); err != nil {
				fatal = fmt.Errorf("install %s: %w", target, err)
				return "fail", fatal.Error()
			}
			return "ok", target + " installed"
		}
		run.rep.Distro = name
		if err := c.Install(ctx, name); err != nil {
			fatal = fmt.Errorf("install %s: %w", name, err)
			return "fail", fatal.Error()
		}
		return "ok", name + " installed"
	})
	if fatal != nil {
		run.rep.Distro = ""
		_ = save()
		return run.rep, fatal
	}

	// terminal: the font and the Windows Terminal fragment; a failure is reported, not fatal.
	run.phase(phaseTerminal, "installing the terminal font and profile", func() (string, string) {
		if !m.Terminal {
			return "skipped", "not chosen"
		}
		return e.windowsTerminal(ctx, m, &run.rep)
	})
	return run.rep, save()
}

// windowsPowerShellSetup runs Umbra's native Windows PowerShell 7 stack (no WSL required):
// skips wsl_enable, runs config/powershell/bootstrap.ps1 when present (or deploys embedded config
// via Apply), and writes the Windows Terminal font + Umbra PowerShell 7 fragment.
func (e *engine) windowsPowerShellSetup(ctx context.Context, m umbra.WindowsManifest, run *windowsRun, save func() error) (umbra.WindowsReport, error) {
	run.phase(phaseWSLEnable, "checking target", func() (string, string) {
		return "skipped", "native PowerShell 7 selected (no WSL required)"
	})
	var fatal error
	run.phase(phaseDistroInstall, "configuring Umbra PowerShell 7 stack", func() (string, string) {
		run.rep.Distro = "powershell"
		if policy, err := e.scriptPolicy(ctx); err == nil && policy.Blocks() && policy.ByGroupPolicy() {
			fatal = errors.New(policy.GroupPolicyNotice())
			return "fail", fatal.Error()
		}
		if script := e.findPowerShellBootstrap(); script != "" && e.runner.LookPath("pwsh") {
			args := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "-Theme", string(m.Theme)}
			if m.Prompt != "" {
				args = append(args, "-Prompt", string(m.Prompt))
			}
			out, err := e.runner.Run(ctx, "pwsh", args...)
			if err != nil {
				msg := strings.TrimSpace(out)
				if msg == "" {
					msg = err.Error()
				}
				fatal = fmt.Errorf("PowerShell bootstrap failed: %s", msg)
				return "fail", fatal.Error()
			}
			return "ok", "PowerShell 7 stack bootstrapped via " + script
		}
		res, err := e.Apply(umbra.Selection{Mode: umbra.ModePersonal, Theme: m.Theme, Prompt: m.Prompt}, umbra.ApplyOptions{}, nil)
		if err != nil {
			fatal = fmt.Errorf("PowerShell config apply failed: %w", err)
			return "fail", fatal.Error()
		}
		return "ok", fmt.Sprintf("PowerShell config applied (%d changed, %d unchanged)", res.ConfigsChanged, res.ConfigsUnchanged)
	})
	if fatal != nil {
		run.rep.Distro = ""
		_ = save()
		return run.rep, fatal
	}
	run.phase(phaseTerminal, "installing the terminal font and profile", func() (string, string) {
		if !m.Terminal {
			return "skipped", "not chosen"
		}
		return e.windowsTerminal(ctx, m, &run.rep)
	})
	return run.rep, save()
}

// scriptPolicy reads PowerShell 7's execution policy; without pwsh there is none to read.
func (e *engine) scriptPolicy(ctx context.Context) (winsys.ScriptPolicy, error) {
	if !e.runner.LookPath("pwsh") {
		return winsys.ScriptPolicy{}, errors.New("pwsh is not installed")
	}
	return winsys.ReadScriptPolicy(ctx, e.runner)
}

// powershellDoctorChecks says whether PowerShell 7 can load Umbra's profile on this host.
func (e *engine) powershellDoctorChecks(ctx context.Context) []umbra.CheckResult {
	policy, err := e.scriptPolicy(ctx)
	if err != nil {
		return nil
	}
	c := umbra.CheckResult{Name: "powershell-policy", Category: "environment", Status: umbra.CheckPass,
		Message: "PowerShell 7 can load its profile (" + policy.Policy + ")"}
	installed := len(e.detectPowerShellExisting()) > 0
	switch {
	case policy.Blocks() && policy.ByGroupPolicy():
		c.Status, c.Message = umbra.CheckWarn, fmt.Sprintf("Group Policy (%s: %s) stops unsigned scripts: PowerShell 7 can't load Umbra's profile", policy.Scope, policy.Policy)
		c.Hint = "ask your IT team to allow RemoteSigned for PowerShell 7, or use Umbra in WSL, which is not affected"
	case !installed:
		return nil
	case policy.NeedsFlag():
		cmd, _ := readFragmentPwsh(e.probe.Getenv("LOCALAPPDATA"))
		if strings.Contains(cmd, "-ExecutionPolicy") {
			c.Message = "scripts are off by default here (Restricted): the Umbra terminal profile allows its own"
			break
		}
		c.Status, c.Message = umbra.CheckWarn, "scripts are off by default here (Restricted): PowerShell 7 can't load Umbra's profile"
		c.Hint = "run install.ps1 again: it sets up an Umbra terminal profile that starts pwsh with -ExecutionPolicy RemoteSigned"
	case policy.Blocks():
		c.Status, c.Message = umbra.CheckWarn, fmt.Sprintf("the %s policy of %s stops unsigned scripts: PowerShell 7 can't load Umbra's profile", policy.Policy, policy.Scope)
		c.Hint = "sign the profile, or start PowerShell with: pwsh -ExecutionPolicy RemoteSigned"
	}
	return []umbra.CheckResult{c}
}

// readFragmentPwsh returns the command line of the deployed Umbra PowerShell 7 terminal profile.
func readFragmentPwsh(localAppData string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(localAppData, "Microsoft", "Windows Terminal", "Fragments", "Umbra", "umbra-powershell.json"))
	if err != nil {
		return "", false
	}
	var doc struct {
		Profiles []struct {
			Commandline string `json:"commandline"`
		} `json:"profiles"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Profiles) == 0 {
		return "", false
	}
	return doc.Profiles[0].Commandline, true
}

// findPowerShellBootstrap locates config/powershell/bootstrap.ps1 from SourceDir, SelfPath
// ancestors, or the current working directory.
func (e *engine) findPowerShellBootstrap() string {
	var roots []string
	if e.opts.SourceDir != "" {
		roots = append(roots, e.opts.SourceDir)
	}
	if e.opts.SelfPath != "" {
		d := filepath.Dir(e.opts.SelfPath)
		for range 5 {
			roots = append(roots, d)
			next := filepath.Dir(d)
			if next == d {
				break
			}
			d = next
		}
	}
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, wd)
	}
	for _, r := range roots {
		for _, rel := range []string{
			filepath.Join("config", "powershell", "bootstrap.ps1"),
			filepath.Join("share", "powershell", "bootstrap.ps1"),
		} {
			p := filepath.Join(r, rel)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
	}
	return ""
}

// windowsTerminal installs the font and writes the fragment for rep.Distro.
func (e *engine) windowsTerminal(ctx context.Context, m umbra.WindowsManifest, rep *umbra.WindowsReport) (string, string) {
	lad := e.probe.Getenv("LOCALAPPDATA")
	if strings.TrimSpace(lad) == "" {
		return "fail", "LOCALAPPDATA is not set"
	}
	var font winsys.FontResult
	if pin, err := winsys.LoadFontPin(e.fsys); err != nil {
		font = winsys.FontResult{Face: winsys.FallbackFace, Reason: err.Error()}
	} else {
		font = winsys.InstallFont(ctx, e.runner, e.fontGet(), lad, pin)
	}
	rep.Font = font.Face
	if !font.Installed {
		rep.FontReason = font.Reason
	}
	var data []byte
	var err error
	var fragPath string
	if rep.Distro == "powershell" {
		policy, _ := e.scriptPolicy(ctx) // unknown: the plain command line
		data, err = winsys.PowerShellFragment(m.Theme, font.Face, policy)
	} else {
		guids := winsys.DiscoverWSLProfileGUIDs(lad, e.probe.Getenv("ProgramData"), rep.Distro)
		data, err = winsys.FragmentWithGUIDs(rep.Distro, "", m.Theme, font.Face, guids)
	}
	if err != nil {
		return "fail", err.Error()
	}
	fragPath, err = winsys.WriteDistroFragment(lad, rep.Distro, data)
	if err != nil {
		return "fail", err.Error()
	}
	rep.Hints = winsys.DefaultsHint(lad)
	msg := "the Umbra profile is in " + fragPath + " with " + font.Face
	if !font.Installed && font.Reason != "" {
		msg += " (" + font.Reason + ")"
	}
	return "ok", msg
}

// runOnceCommand is what Windows runs at the next sign-in, in a console of its own that closes
// when umbra.exe exits: --pause-on-exit keeps a failure on screen until Enter. The quotes are
// fine: a registry value is not a wsl.exe argument.
func (e *engine) runOnceCommand() string {
	self := e.opts.SelfPath
	if self == "" {
		if exe, err := os.Executable(); err == nil {
			self = exe
		}
	}
	return `"` + self + `" setup --resume --pause-on-exit`
}

func (e *engine) fontGet() func(string) ([]byte, error) {
	if e.winGet != nil {
		return e.winGet
	}
	return httpGetBytes
}

// httpGetBytes is a plain GET with a timeout, for the pinned font zip (checked by its SHA-256).
func httpGetBytes(url string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}
