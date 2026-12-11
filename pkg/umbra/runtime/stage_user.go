package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// handoffPath is where root leaves the user stage's result for the run it hands to the user.
func handoffPath(env umbra.Environment) string { return filepath.Join(setupDir(env), "handoff.json") }

// userStage creates the manifest's user (D2): Linux and root only. It makes sure the user exists
// with sudo, sets the password of a user it created, makes it the WSL default user in WSL, and
// copies Umbra to it. Run as that user (the run root handed over), it reports what root did.
func (r *stageRun) userStage(ctx context.Context) stages.Outcome {
	if r.env.OS != umbra.OSLinux {
		return stages.Outcome{Skipped: true}
	}
	if !r.env.IsRoot {
		return r.userFromHandoff()
	}
	if r.user == nil {
		return stages.Outcome{Skipped: true}
	}
	name := r.user.Name
	out := stages.Outcome{Counts: map[string]int{"created": 0}}
	r.send("user", name, "start", name)
	if r.opts.DryRun {
		r.send("user", name, "dry-run", name)
		return out
	}
	fail := func(err error) stages.Outcome {
		r.send("user", name, "fail", err.Error())
		out.Err = err
		return out
	}
	if r.e.opts.SelfPath == "" {
		return fail(fmt.Errorf("the path of the running umbra is unknown: it cannot be copied to %s", name))
	}
	run, root := r.cmds(), r.e.opts.Root
	exists := sysuser.Exists(ctx, run, name)
	switch {
	case !exists && !r.user.Create:
		return fail(fmt.Errorf("user %s does not exist, and user.create is false", name))
	case !exists && r.password == "":
		return fail(fmt.Errorf("user %s: a new user needs a password (--password-stdin)", name))
	case !exists:
		// Checked before useradd: a password chpasswd refuses would leave a user without one.
		if err := sysuser.CheckPassword(r.password); err != nil {
			return fail(fmt.Errorf("user %s: %w", name, err))
		}
	}
	// sudo and Arch's wheel group are made usable either way; only a new user is created.
	created := false
	var err error
	if r.user.Create {
		created, err = sysuser.Ensure(ctx, run, root, r.env.Distro, name)
	} else {
		err = sysuser.EnsureSudo(ctx, run, root, r.env.Distro)
	}
	if err != nil {
		return fail(err)
	}
	if created {
		if err := sysuser.SetPassword(ctx, run, name, r.password); err != nil {
			return fail(err)
		}
		out.Counts["created"] = 1
	}
	if r.env.IsWSL {
		if err := sysuser.SetWSLDefault(root, name); err != nil {
			return fail(fmt.Errorf("make %s the WSL default user: %w", name, err))
		}
	}
	acct, err := r.e.lookupUser(name)
	if err != nil {
		return fail(fmt.Errorf("look up user %s: %w", name, err))
	}
	if r.e.opts.AIDir == "" {
		msg := fmt.Sprintf("no AI directory to give %s (set UM_AI_DIR, or install.sh puts it in ~/.local/share/umbra/ai): the ai and agents stages need it", name)
		r.send("user", name, "warn", msg)
		r.pending = append(r.pending, msg)
	}
	if err := sysuser.InstallFor(acct.Home, acct.UID, acct.GID, r.e.opts.SelfPath, r.e.opts.AIDir); err != nil {
		return fail(fmt.Errorf("install umbra for %s: %w", name, err))
	}
	r.send("user", name, "ok", acct.Home)
	return out
}

// userFromHandoff is the user stage of the run root handed over: root's result, from
// handoff.json; skipped when root handed nothing over.
func (r *stageRun) userFromHandoff() stages.Outcome {
	raw, err := os.ReadFile(handoffPath(r.env))
	if errors.Is(err, fs.ErrNotExist) {
		return stages.Outcome{Skipped: true}
	}
	if err != nil {
		return stages.Outcome{Err: err}
	}
	var res umbra.StageResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return stages.Outcome{Err: fmt.Errorf("read %s: %w", handoffPath(r.env), err)}
	}
	if res.Status != umbra.StageOK {
		return stages.Outcome{Skipped: true}
	}
	return stages.Outcome{Counts: res.Counts}
}
