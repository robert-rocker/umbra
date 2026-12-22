package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/internal/wsl"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// baseRequiredTools are checked in every fresh-login doctor probe; nvim is added unless the
// saved manifest explicitly selected the minimal profile (which omits neovim).
var baseRequiredTools = []string{"starship", "zoxide", "fzf", "eza", "bat"}

func requiredLoginTools(profile umbra.Profile) []string {
	tools := append([]string(nil), baseRequiredTools...)
	if profile != umbra.ProfileMinimal {
		tools = append(tools, "nvim")
	}
	return tools
}

// freshLoginProbe builds a shell probe with zero double quotes (ADR 0042) that prints:
//
//	USER=<name>
//	SHELL=<login shell path>
//	MISSING=<tool>   (zero or more lines)
//	STARSHIP_CFG=ok|missing
func freshLoginProbe(shellName string, tools []string) string {
	toolList := strings.Join(tools, " ")
	if path.Base(shellName) == "fish" {
		return "printf 'USER=%s\\nSHELL=%s\\n' (id -un) (getent passwd (id -un) | cut -d: -f7); " +
			"for t in " + toolList + "; type -q $t; or echo MISSING=$t; end; " +
			"if test -f ~/.config/starship.toml; or begin; set -q STARSHIP_CONFIG; and test -f $STARSHIP_CONFIG; end; " +
			"echo STARSHIP_CFG=ok; else; echo STARSHIP_CFG=missing; end"
	}
	return "printf 'USER=%s\\nSHELL=%s\\n' $(id -un) $(getent passwd $(id -un) | cut -d: -f7); " +
		"for t in " + toolList + "; do command -v $t >/dev/null 2>&1 || echo MISSING=$t; done; " +
		"if [ -f $HOME/.config/starship.toml ]; then echo STARSHIP_CFG=ok; " +
		"elif [ x != x${STARSHIP_CONFIG:-} ] && [ -f $STARSHIP_CONFIG ]; then echo STARSHIP_CFG=ok; " +
		"else echo STARSHIP_CFG=missing; fi"
}

type probeResult struct {
	User        string
	Shell       string
	Missing     []string
	StarshipCfg string
}

func parseProbeOutput(out string) probeResult {
	var res probeResult
	for _, raw := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "USER="):
			res.User = strings.TrimPrefix(line, "USER=")
		case strings.HasPrefix(line, "SHELL="):
			res.Shell = strings.TrimPrefix(line, "SHELL=")
		case strings.HasPrefix(line, "MISSING="):
			if t := strings.TrimPrefix(line, "MISSING="); t != "" {
				res.Missing = append(res.Missing, t)
			}
		case strings.HasPrefix(line, "STARSHIP_CFG="):
			res.StarshipCfg = strings.TrimPrefix(line, "STARSHIP_CFG=")
		}
	}
	return res
}

func evaluateProbeResult(name, distro string, got probeResult, wantUser, wantShell string) umbra.CheckResult {
	hint := ""
	if distro != "" {
		hint = fmt.Sprintf("Run `wsl --terminate %s` and reopen.", distro)
	}
	var problems []string
	if wantUser != "" && got.User != wantUser {
		problems = append(problems, fmt.Sprintf("user is %q, want %q", got.User, wantUser))
	}
	if wantShell != "" && path.Base(got.Shell) != wantShell {
		problems = append(problems, fmt.Sprintf("login shell is %q, want %q", got.Shell, wantShell))
	}
	if len(got.Missing) > 0 {
		problems = append(problems, "missing tools: "+strings.Join(got.Missing, ", "))
	}
	if got.StarshipCfg != "ok" {
		problems = append(problems, "STARSHIP_CONFIG or ~/.config/starship.toml is missing")
	}
	if len(problems) > 0 {
		return umbra.CheckResult{
			Name:     name,
			Category: "environment",
			Status:   umbra.CheckFail,
			Message:  strings.Join(problems, "; "),
			Hint:     hint,
		}
	}
	return umbra.CheckResult{
		Name:     name,
		Category: "environment",
		Status:   umbra.CheckPass,
		Message:  fmt.Sprintf("user %s, shell %s, tools and starship config ready", got.User, path.Base(got.Shell)),
	}
}

func restartHint(distro string) string {
	return fmt.Sprintf("Run `wsl --terminate %s` and reopen.", distro)
}

func parsePasswdShell(line string) string {
	parts := strings.Split(strings.TrimSpace(strings.ReplaceAll(line, "\r", "")), ":")
	if len(parts) >= 7 {
		return parts[6]
	}
	return ""
}

// wslDoctorChecks runs Windows-side fresh-login checks against the configured WSL distro:
// one with NO -u flag (matching WSL default user behavior) and one with the exact Windows
// Terminal fragment commandline (when present).
func (e *engine) wslDoctorChecks(ctx context.Context) []umbra.CheckResult {
	saved, ok, err := loadWindowsSaved(e.windowsStatePath())
	if err != nil || !ok || saved.Distro == "" || saved.Distro == "powershell" {
		return nil
	}
	distro := saved.Distro
	hint := restartHint(distro)

	confOut, err := e.runner.Run(ctx, "wsl.exe", "-d", distro, "-u", "root", "--exec", "cat", "/etc/wsl.conf")
	if err != nil {
		return []umbra.CheckResult{{
			Name: "wsl-fresh-login", Category: "environment", Status: umbra.CheckFail,
			Message: fmt.Sprintf("could not read /etc/wsl.conf in %s: %v", distro, err),
			Hint:    hint,
		}}
	}
	wantUser := wsl.ParseDefaultUser(confOut)
	if wantUser == "" {
		return []umbra.CheckResult{{
			Name: "wsl-fresh-login", Category: "environment", Status: umbra.CheckFail,
			Message: fmt.Sprintf("/etc/wsl.conf in %s has no [user] default=<name>", distro),
			Hint:    hint,
		}}
	}

	passwdOut, _ := e.runner.Run(ctx, "wsl.exe", "-d", distro, "-u", "root", "--exec", "getent", "passwd", wantUser)
	loginShellPath := parsePasswdShell(passwdOut)
	wantShell := path.Base(loginShellPath)
	var profile umbra.Profile
	if saved.Manifest.ManifestPath != "" {
		if m, merr := setupfile.Load(saved.Manifest.ManifestPath); merr == nil {
			profile = m.Profile
			if wantShell == "" && m.Shell.Name != "" {
				wantShell = string(m.Shell.Name)
			}
		}
	}
	if wantShell == "" || wantShell == "." || wantShell == "/" {
		wantShell = string(umbra.ShellFish)
	}
	if loginShellPath == "" {
		loginShellPath = "/usr/bin/" + wantShell
	}

	tools := requiredLoginTools(profile)
	probe := freshLoginProbe(wantShell, tools)
	checks := []umbra.CheckResult{
		runWSLFreshLoginCheck(ctx, e.runner, distro, wantUser, wantShell, loginShellPath, probe),
	}

	if lad := strings.TrimSpace(e.probe.Getenv("LOCALAPPDATA")); lad != "" {
		if profArgs, ok := readFragmentCommandline(lad, distro); ok {
			checks = append(checks, runWSLProfileCheck(ctx, e.runner, distro, profArgs, wantUser, wantShell, loginShellPath, probe))
		}
	}
	return checks
}

func runWSLFreshLoginCheck(ctx context.Context, r providers.Runner, distro, wantUser, wantShell, loginShellPath, probe string) umbra.CheckResult {
	hint := restartHint(distro)
	idOut, err := r.Run(ctx, "wsl.exe", "-d", distro, "--exec", "sh", "-c", "id -un")
	if err != nil {
		return umbra.CheckResult{
			Name: "wsl-fresh-login", Category: "environment", Status: umbra.CheckFail,
			Message: fmt.Sprintf("could not check default user in %s: %v", distro, err),
			Hint:    hint,
		}
	}
	if gotUser := strings.TrimSpace(idOut); gotUser != wantUser {
		return umbra.CheckResult{
			Name: "wsl-fresh-login", Category: "environment", Status: umbra.CheckFail,
			Message: fmt.Sprintf("default login opens as %q instead of %q (distro may not have restarted)", gotUser, wantUser),
			Hint:    hint,
		}
	}
	out, err := r.Run(ctx, "wsl.exe", "-d", distro, "--exec", loginShellPath, "-lic", probe)
	if err != nil && strings.TrimSpace(out) == "" {
		return umbra.CheckResult{
			Name: "wsl-fresh-login", Category: "environment", Status: umbra.CheckFail,
			Message: fmt.Sprintf("fresh login check failed in %s: %v", distro, err),
			Hint:    hint,
		}
	}
	return evaluateProbeResult("wsl-fresh-login", distro, parseProbeOutput(out), wantUser, wantShell)
}

func readFragmentCommandline(localAppData, distro string) ([]string, bool) {
	p := filepath.Join(localAppData, "Microsoft", "Windows Terminal", "Fragments", "Umbra", "umbra.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var doc struct {
		Profiles []struct {
			Commandline string `json:"commandline"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, false
	}
	prefix := "wsl.exe -d " + distro + " "
	for _, prof := range doc.Profiles {
		if strings.HasPrefix(prof.Commandline, prefix) {
			fields := strings.Fields(prof.Commandline)
			if len(fields) >= 2 {
				return fields, true
			}
		}
	}
	return nil, false
}

func runWSLProfileCheck(ctx context.Context, r providers.Runner, distro string, profCmd []string, wantUser, wantShell, loginShellPath, probe string) umbra.CheckResult {
	hint := restartHint(distro)
	for _, a := range profCmd {
		if strings.Contains(a, `"`) {
			return umbra.CheckResult{
				Name: "wsl-terminal-profile", Category: "environment", Status: umbra.CheckFail,
				Message: "Windows Terminal profile commandline contains a double quote (ADR 0042)",
				Hint:    hint,
			}
		}
	}
	args := append(append([]string(nil), profCmd[1:]...), "--exec", loginShellPath, "-lic", probe)
	out, err := r.Run(ctx, profCmd[0], args...)
	if err != nil && strings.TrimSpace(out) == "" {
		return umbra.CheckResult{
			Name: "wsl-terminal-profile", Category: "environment", Status: umbra.CheckFail,
			Message: fmt.Sprintf("Windows Terminal profile check failed for %s: %v", distro, err),
			Hint:    hint,
		}
	}
	return evaluateProbeResult("wsl-terminal-profile", distro, parseProbeOutput(out), wantUser, wantShell)
}

// linuxFreshLoginChecks runs inside Linux/WSL when a setup manifest exists. It checks the
// user's login shell directly, and on WSL with wsl.exe available (outside a Windows handoff
// that hasn't restarted yet) also checks `wsl.exe -d <distro>` with no -u flag.
func (e *engine) linuxFreshLoginChecks(ctx context.Context, env umbra.Environment, includeWSLDefault bool) []umbra.CheckResult {
	mPath := setupfile.DefaultPath(env)
	m, err := setupfile.Load(mPath)
	if err != nil {
		return nil
	}
	wantShell := string(m.Shell.Name)
	if wantShell == "" {
		wantShell = string(umbra.ShellFish)
	}
	wantUser := env.User
	if m.User != nil && m.User.Name != "" {
		wantUser = m.User.Name
	}
	tools := requiredLoginTools(m.Profile)
	probe := freshLoginProbe(wantShell, tools)
	var out []umbra.CheckResult

	if includeWSLDefault && env.Target == umbra.TargetWSL {
		if distro := strings.TrimSpace(e.probe.Getenv("WSL_DISTRO_NAME")); distro != "" && e.runner.LookPath("wsl.exe") && wantUser != "" {
			shellPath := "/usr/bin/" + wantShell
			if pOut, perr := e.runner.Run(ctx, "getent", "passwd", wantUser); perr == nil {
				if p := parsePasswdShell(pOut); p != "" {
					shellPath = p
				}
			}
			out = append(out, runWSLFreshLoginCheck(ctx, e.runner, distro, wantUser, wantShell, shellPath, probe))
		}
	}

	if !env.IsRoot && wantUser != "" && e.runner.LookPath(wantShell) {
		if chk, ok := runLocalFreshLoginCheck(ctx, e.runner, wantUser, wantShell, env.Target == umbra.TargetWSL, e.probe.Getenv("WSL_DISTRO_NAME"), tools); ok {
			out = append(out, chk)
		}
	}
	return out
}

func runLocalFreshLoginCheck(ctx context.Context, r providers.Runner, wantUser, wantShell string, isWSL bool, distro string, tools []string) (umbra.CheckResult, bool) {
	shellPath := "/usr/bin/" + wantShell
	if pOut, perr := r.Run(ctx, "getent", "passwd", wantUser); perr == nil {
		if p := parsePasswdShell(pOut); p != "" {
			shellPath = p
		}
	}
	out, err := r.Run(ctx, shellPath, "-lic", freshLoginProbe(wantShell, tools))
	if err != nil && strings.TrimSpace(out) == "" {
		return umbra.CheckResult{}, false
	}
	parsed := parseProbeOutput(out)
	if parsed.User == "" && parsed.Shell == "" && parsed.StarshipCfg == "" {
		return umbra.CheckResult{}, false
	}
	hintDistro := ""
	if isWSL && distro != "" {
		hintDistro = distro
	}
	return evaluateProbeResult("fresh-login", hintDistro, parsed, wantUser, wantShell), true
}
