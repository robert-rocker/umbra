package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/internal/fishplug"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// shellStage installs the chosen shell, makes it the login shell and, for fish, installs the
// pinned plugins (D16). Linux only. Bash is what the system has: nothing is installed or changed.
// It is fatal: a run without its shell is not what the person asked for (D24).
func (r *stageRun) shellStage(ctx context.Context) stages.Outcome {
	if r.env.OS != umbra.OSLinux {
		return stages.Outcome{Skipped: true}
	}
	shell := r.shell.Name
	out := stages.Outcome{Counts: map[string]int{}}
	if shell == umbra.ShellBash || shell == "" {
		return out
	}
	name := string(shell)
	r.send("shell", name, "start", name)
	fail := func(err error) stages.Outcome {
		r.send("shell", name, "fail", err.Error())
		out.Err = err
		return out
	}

	out.Counts["packages"] = 0
	for _, act := range r.plan.Actions {
		if act.Kind != umbra.ActionInstallPackage || act.NoOp || act.Component != name {
			continue
		}
		if r.opts.DryRun {
			out.Counts["packages"]++
			r.send("shell", act.ID, "dry-run", act.Target)
			continue
		}
		prov, ok := r.e.providers[act.Provider]
		if !ok {
			return fail(fmt.Errorf("unknown package provider %q for %s", act.Provider, act.ID))
		}
		if err := prov.Install(ctx, r.cmds(), r.env, act.Target); err != nil {
			return fail(fmt.Errorf("install %s: %w", name, err))
		}
		out.Counts["packages"]++
	}

	makeDefault := (r.shell.MakeDefault == nil || *r.shell.MakeDefault) && !r.env.IsOmarchy
	if r.opts.DryRun {
		r.send("shell", name, "dry-run", name)
		return out
	}
	if makeDefault {
		path := r.shellPath(ctx, name)
		if err := r.registerShell(ctx, path); err != nil {
			return fail(err)
		}
		if r.env.User == "" {
			return fail(fmt.Errorf("the login shell cannot be set: the user name is unknown"))
		}
		if err := r.asRoot(ctx, "chsh", "-s", path, r.env.User); err != nil {
			return fail(fmt.Errorf("make %s the login shell: %w", name, err))
		}
		out.Counts["login_shell"] = 1
	}

	if shell == umbra.ShellFish {
		pins, err := r.e.loadFishPins()
		if err != nil {
			return fail(err)
		}
		get := r.e.fishGet
		if get == nil {
			get = httpGet
		}
		if err := fishplug.Install(ctx, get, pins, filepath.Join(r.env.HomeDir, ".config", "fish")); err != nil {
			return fail(err)
		}
		out.Counts["plugins"] = len(pins)
	}
	if shell == umbra.ShellZsh {
		n, err := r.e.installZshPlugins(ctx, r.env.HomeDir)
		if err != nil {
			return fail(err)
		}
		out.Counts["plugins"] = n
	}
	r.send("shell", name, "ok", name)
	return out
}

// asRoot runs a command as root: directly when Umbra is root, through a sudo that never asks on
// the terminal otherwise.
func (r *stageRun) asRoot(ctx context.Context, name string, args ...string) error {
	if !r.env.IsRoot {
		_, err := providers.RunRoot(r.cmds(), ctx, name, args...)
		return err
	}
	_, err := r.cmds().Run(ctx, name, args...)
	return err
}

// shellPath is where the installed shell is, from the runner's `command -v`; /usr/bin/<name>
// when it cannot say.
func (r *stageRun) shellPath(ctx context.Context, name string) string {
	out, err := r.cmds().Run(ctx, "sh", "-c", `command -v "$1"`, "sh", name)
	if p := strings.TrimSpace(out); err == nil && strings.HasPrefix(p, "/") && !strings.ContainsAny(p, "\n ") {
		return p
	}
	return "/usr/bin/" + name
}

// registerShell adds path to /etc/shells when it is not listed: chsh refuses a shell that is not.
// A system with no /etc/shells is left alone (chsh then says so), and a last line with no
// newline is not run into the new one.
func (r *stageRun) registerShell(ctx context.Context, path string) error {
	file := filepath.Join(r.e.opts.Root, "/etc/shells")
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read /etc/shells: %w", err)
	}
	if slices.Contains(strings.Split(string(raw), "\n"), path) {
		return nil
	}
	prefix := ""
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		prefix = "\n"
	}
	// The text and the file are arguments, not spliced into the script.
	if err := r.asRoot(ctx, "sh", "-c", `printf '%s%s\n' "$1" "$2" >> "$3"`, "sh", prefix, path, file); err != nil {
		return fmt.Errorf("add %s to /etc/shells: %w", path, err)
	}
	return nil
}

// loadFishPins reads manifests/fish.json (or the engine's override).
func (e *engine) loadFishPins() ([]fishplug.Pin, error) {
	if e.fishPins != nil {
		return e.fishPins, nil
	}
	raw, err := fs.ReadFile(e.fsys, "fish.json")
	if err != nil {
		return nil, fmt.Errorf("read fish.json: %w", err)
	}
	var doc struct {
		Plugins []fishplug.Pin `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse fish.json: %w", err)
	}
	return doc.Plugins, nil
}

// loadZshPins reads manifests/zsh.json (or the engine's override).
func (e *engine) loadZshPins() ([]fishplug.Pin, error) {
	if e.zshPins != nil {
		return e.zshPins, nil
	}
	raw, err := fs.ReadFile(e.fsys, "zsh.json")
	if err != nil {
		return nil, fmt.Errorf("read zsh.json: %w", err)
	}
	var doc struct {
		Plugins []fishplug.Pin `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse zsh.json: %w", err)
	}
	return doc.Plugins, nil
}

// installZshPlugins installs pinned Antidote/Zsh plugins into homeDir.
func (e *engine) installZshPlugins(ctx context.Context, homeDir string) (int, error) {
	pins, err := e.loadZshPins()
	if err != nil {
		return 0, err
	}
	get := e.zshGet
	if get == nil {
		get = httpGet
	}
	if err := fishplug.InstallZsh(ctx, get, pins, homeDir); err != nil {
		return 0, err
	}
	return len(pins), nil
}

// httpGet downloads a plugin tarball from codeload.github.com (no API, no token).
func httpGet(url string) (io.ReadCloser, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

// shellThenRelease runs the shell stage, then releases root: no later stage needs it.
func (r *stageRun) shellThenRelease(ctx context.Context) stages.Outcome {
	out := r.shellStage(ctx)
	if r.rootWorkDone != nil {
		r.rootWorkDone()
	}
	return out
}
