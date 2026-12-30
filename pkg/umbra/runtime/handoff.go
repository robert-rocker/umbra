package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/robert-rocker/umbra/internal/platform"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// handoff hands a root run to the user the user stage made (D2). Root grants the user sudo
// without a password for the child (revoked when the child returns, and on return, panics and a
// cancelled ctx included; a failed revoke is always part of the error), gives it the manifest and the user stage's
// result, and runs `umbra setup` as the user up to the agents stage, the JIRA secrets on its
// stdin (never the passwords). The child's events are re-emitted, as they come when the
// runner is a StreamRunner. The
// stages after agents (logins, report) run here, each command as the user. The report merges
// detect and user from root, base to agents from the child, the rest from here; it is written
// to the user's state dir.
func (e *engine) handoff(ctx context.Context, in handoffIn, emit umbra.EventHandler) (rep umbra.SetupReport, err error) {
	acct, m, mode, secrets, root := in.acct, in.manifest, in.mode, in.secrets, in.stages
	rep = umbra.SetupReport{Mode: mode, Manifest: m, Stages: root, Pending: in.pending}
	if err := sysuser.RemoveStaleSetupSudo(e.opts.Root); err != nil {
		return rep, err
	}
	// The child, and root's later logins and report, run through runuser. Ensured here, not in
	// the user stage: a resumed run skips that stage but still hands over.
	if err := sysuser.EnsureRunuser(ctx, e.runner, platform.Detect(e.probe).Distro); err != nil {
		return rep, err
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	revoke, err := sysuser.GrantSetupSudo(ctx, e.runner, e.opts.Root, acct.Name)
	if err != nil {
		return rep, fmt.Errorf("let %s use sudo for the run: %w", acct.Name, err)
	}
	// The grant is revoked as soon as the child returns (the stages after it need no sudo), and
	// again on return as the safety net: panics and early returns included. Removing it twice is
	// harmless.
	revokeFailed := false
	defer func() {
		// Never silent: a grant left in place is joined to whatever else went wrong.
		if rerr := revoke(); rerr != nil && !revokeFailed {
			err = errors.Join(err, rerr)
		}
	}()

	// Before the child: a rule that beats the grant would leave its first package to a sudo that
	// cannot ask.
	if err := sysuser.CheckSetupSudo(ctx, e.runner, acct.Name); err != nil {
		return rep, err
	}

	env := e.envFor(acct)
	own := func(p string) error { return sysuser.ChownUnder(acct.Home, p, acct.UID, acct.GID) }
	manifest := setupfile.DefaultPath(env)
	if err := setupfile.Save(manifest, m); err != nil {
		return rep, fmt.Errorf("write the manifest for %s: %w", acct.Name, err)
	}
	if err := own(manifest); err != nil {
		return rep, err
	}
	if err := writeHandoff(handoffPath(env), root); err != nil {
		return rep, err
	}
	if err := own(handoffPath(env)); err != nil {
		return rep, err
	}

	if err := ctx.Err(); err != nil { // the deferred revoke still runs
		return rep, err
	}
	stdin, err := json.Marshal(struct {
		JiraToken string `json:"jira_token"`
		JiraEmail string `json:"jira_email"`
	}{secrets.JiraToken, secrets.JiraEmail})
	if err != nil {
		return rep, err
	}
	until := umbra.StageAgents
	if in.until != "" && stageRank(in.until) < stageRank(umbra.StageAgents) {
		until = in.until
	}
	args := childArgs(acct, manifest, mode, until, in.resume)
	cr := &childReader{emit: emit}
	var runErr error
	if sr, ok := e.runner.(providers.StreamRunner); ok {
		// Events reach emit as the child prints them.
		runErr = sr.RunStream(ctx, string(stdin)+"\n", cr.line, "runuser", args...)
		if runErr != nil {
			cr.last = runErr.Error() // holds the child's stderr
		}
	} else {
		var out string
		out, runErr = providers.RunInput(e.runner, ctx, string(stdin)+"\n", "runuser", args...)
		for _, line := range strings.Split(out, "\n") {
			cr.line(line)
		}
	}
	child := cr.rep
	var childErr error
	if child == nil {
		last := cr.last
		if last == "" && runErr != nil {
			last = runErr.Error()
		}
		childErr = fmt.Errorf("umbra setup as %s ended without a report: %s", acct.Name, last)
	}
	if rerr := revoke(); rerr != nil {
		revokeFailed = true // reported here; the deferred revoke still tries again
		return rep, errors.Join(childErr, rerr)
	}
	if childErr != nil {
		return rep, childErr
	}

	rep.Mode, rep.Manifest = child.Mode, child.Manifest
	rep.Pending = append(slices.Clone(in.pending), child.Pending...)
	for _, s := range child.Stages {
		if r := stageRank(s.Name); r > stageRank(umbra.StageUser) && r <= stageRank(umbra.StageAgents) {
			rep.Stages = append(rep.Stages, s)
		}
	}
	post := &stageRun{e: e, env: env, emit: emit, runner: asUser(e.runner, acct.Name, acct.Home), mode: rep.Mode,
		shell:  rep.Manifest.Shell,
		aiDir:  filepath.Join(acct.Home, ".local", "share", "umbra", "ai"),
		envNow: func() umbra.Environment { return e.envFor(acct) }}
	if in.run != nil {
		post.logins, post.login, post.mdSources, post.aiTools, post.toolIDs = in.run.logins, in.run.login, in.run.mdSources, in.run.aiTools, in.run.toolIDs
	}
	var after []stages.Stage
	for _, s := range post.setupStages() {
		if stageRank(s.Name()) > stageRank(umbra.StageAgents) {
			after = append(after, s)
		}
	}
	if post.fatal(rep.Stages) || (in.until != "" && stageRank(in.until) <= stageRank(umbra.StageAgents)) {
		for _, s := range after {
			rep.Stages = append(rep.Stages, umbra.StageResult{Name: s.Name(), Status: umbra.StageNotRun, Timed: s.Timed()})
			if emit != nil {
				emit(umbra.Event{Phase: "stage", ActionID: string(s.Name()), Status: string(umbra.StageNotRun)})
			}
		}
	} else {
		results, _ := stages.Runner{Stages: after, Until: in.until, Emit: emit}.Run(ctx, false)
		rep.Stages = append(rep.Stages, results...)
	}

	post.markNotOK(rep.Stages)
	post.pendUnfetched(rep.Stages)
	rep.Doctor = post.doctor
	rep.Pending = append(rep.Pending, post.pending...)
	rep.Seconds = 0
	for _, s := range rep.Stages {
		if s.Timed {
			rep.Seconds += s.Seconds
		}
	}
	runErr = post.stagesErr(rep.Stages)
	rep.OK = child.OK && runErr == nil
	report := filepath.Join(setupDir(env), "report.json")
	if err := writeReport(report, rep); err != nil {
		return rep, err
	}
	if err := own(report); err != nil {
		return rep, err
	}
	return rep, runErr
}

// handoffIn is what root passes on: the user, the manifest, the resolved Mode (always given to
// the child), the last stage to run (empty: all), the secrets, and root's own stages (detect,
// user) and pending items.
type handoffIn struct {
	acct     sysuser.Account
	manifest umbra.SetupManifest
	mode     umbra.Mode
	until    umbra.StageName
	resume   bool // --resume: the child skips the stages it finished; else it runs them again
	secrets  umbra.SetupSecrets
	stages   []umbra.StageResult
	pending  []string
	// run is the setup run's own stageRun: what the stages after agents need from the manifest.
	run *stageRun
}

// childArgs are runuser's arguments for the child run: the user's own umbra, in a clean
// environment, up to until (the agents stage, or an earlier --until), in the resolved Mode,
// reading the JIRA secrets from stdin. --resume is passed on only when the run was resumed: a
// plain re-run runs (and repairs) every stage (D24).
func childArgs(acct sysuser.Account, manifest string, mode umbra.Mode, until umbra.StageName, resume bool) []string {
	h, u := acct.Home, acct.Name
	args := []string{"-u", u, "--", "env", "-i", "HOME=" + h, "USER=" + u, "LOGNAME=" + u,
		"PATH=" + h + "/.local/bin:" + h + "/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin",
		h + "/.local/bin/umbra", "setup", "--manifest", manifest}
	if resume {
		args = append(args, "--resume")
	}
	args = append(args, "--events", "--until", string(until), "--secrets-stdin", "--handoff-child")
	if mode != "" {
		args = append(args, "--mode", string(mode))
	}
	return args
}

// writeHandoff writes the user stage's result from root's stages for the child.
func writeHandoff(path string, root []umbra.StageResult) error {
	var user umbra.StageResult
	for _, s := range root {
		if s.Name == umbra.StageUser {
			user = s
		}
	}
	raw, err := json.Marshal(user)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// childReader reads the child's output, JSON lines, one at a time: {"event": …} is re-emitted,
// {"report": …} is its report. last is the last line that is neither, the child's last error.
type childReader struct {
	emit umbra.EventHandler
	rep  *umbra.SetupReport
	last string
}

func (c *childReader) line(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	var msg struct {
		Event  *umbra.Event       `json:"event"`
		Report *umbra.SetupReport `json:"report"`
	}
	if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &msg) == nil && (msg.Event != nil || msg.Report != nil) {
		// Root ran detect and user; the child's own pass over them is not news.
		// The stages after agents are the parent's, which reports them.
		if ev := msg.Event; ev != nil && ev.Phase == "stage" && (stageRank(umbra.StageName(ev.ActionID)) <= stageRank(umbra.StageUser) || stageRank(umbra.StageName(ev.ActionID)) > stageRank(umbra.StageAgents)) {
			msg.Event = nil
		}
		if msg.Event != nil && c.emit != nil {
			c.emit(*msg.Event)
		}
		if msg.Report != nil {
			c.rep = msg.Report
		}
		return
	}
	c.last = line
}

// stagesErr is a merged report's error: the first fatal stage that failed, else the number of
// failed items.
func (r *stageRun) stagesErr(results []umbra.StageResult) error {
	isFatal := map[umbra.StageName]bool{}
	for _, s := range r.setupStages() {
		isFatal[s.Name()] = s.Fatal()
	}
	n := 0
	for _, s := range results {
		switch s.Status {
		case umbra.StageFailed:
			if isFatal[s.Name] {
				first := "failed"
				if len(s.Failures) > 0 {
					first = s.Failures[0]
				}
				return fmt.Errorf("%s: %s", s.Name, first)
			}
			n += len(s.Failures)
		case umbra.StagePartial:
			n += len(s.Failures)
		}
	}
	if n > 0 {
		return fmt.Errorf("setup: %d item(s) failed", n)
	}
	return nil
}

// userRunner runs every command as another user, through runuser, in a clean environment.
type userRunner struct {
	r          providers.Runner
	user, home string
	// environ is the parent's environment for an interactive login (nil: os.Environ).
	environ func() []string
}

// asUser is a Runner that runs each command as user, with home as HOME and the user's own bin
// and mise shims first on PATH.
func asUser(r providers.Runner, user, home string) userRunner {
	return userRunner{r: r, user: user, home: home}
}

// wrap is the whole command line that runs name as the user, runuser included: what a caller
// that cannot go through the Runner (an interactive login) runs.
func (u userRunner) wrap(name string, args []string) []string {
	environ := u.environ
	if environ == nil {
		environ = os.Environ
	}
	argv := u.argv(name, args)
	// env's NAME=value words end where the command starts: right after the PATH entry.
	i := slices.IndexFunc(argv, func(a string) bool { return strings.HasPrefix(a, "PATH=") }) + 1
	out := append([]string{"runuser"}, argv[:i]...)
	out = append(out, loginEnv(environ())...)
	return append(out, argv[i:]...)
}

// loginEnvNames are the parent's variables an interactive login needs (the terminal, the
// browser, the locale, WSL's bridge, the CA bundle and the proxy), besides every LC_*. The
// proxies are passed only without credentials in the URL. Nothing else is: not PATH, HOME or
// the other identity variables, and no token, key, secret, password, GH_* or GITHUB_*.
var loginEnvNames = []string{"TERM", "COLORTERM", "LANG", "LANGUAGE", "LC_ALL", "BROWSER", "DISPLAY", "WAYLAND_DISPLAY",
	"WSL_DISTRO_NAME", "WSL_INTEROP", "WSLENV", "SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "NO_PROXY", "no_proxy",
	"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"}

func loginEnv(environ []string) []string {
	have := map[string]string{}
	var lc []string
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || v == "" {
			continue
		}
		have[k] = v
		if strings.HasPrefix(k, "LC_") && !slices.Contains(loginEnvNames, k) {
			lc = append(lc, k)
		}
	}
	slices.Sort(lc)
	var out []string
	for _, k := range append(slices.Clone(loginEnvNames), lc...) {
		v, ok := have[k]
		if !ok {
			continue
		}
		up := strings.ToUpper(k)
		if strings.Contains(up, "TOKEN") || strings.Contains(up, "KEY") || strings.Contains(up, "SECRET") || strings.Contains(up, "PASSWORD") {
			continue
		}
		if strings.HasSuffix(up, "_PROXY") && up != "NO_PROXY" {
			if u, err := url.Parse(v); err != nil || u.User != nil {
				continue
			}
		}
		out = append(out, k+"="+v)
	}
	return out
}

func (u userRunner) RunStdout(ctx context.Context, name string, args ...string) (string, error) {
	return providers.RunStdout(u.r, ctx, "runuser", u.argv(name, args)...)
}

func (u userRunner) argv(name string, args []string) []string {
	return append([]string{"-u", u.user, "--", "env", "-i", "HOME=" + u.home, "USER=" + u.user,
		"PATH=" + u.home + "/.local/bin:" + u.home + "/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin", name}, args...)
}

func (u userRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return u.r.Run(ctx, "runuser", u.argv(name, args)...)
}

func (u userRunner) RunInput(ctx context.Context, stdin, name string, args ...string) (string, error) {
	return providers.RunInput(u.r, ctx, stdin, "runuser", u.argv(name, args)...)
}

func (u userRunner) LookPath(cmd string) bool {
	if u.home != "" && cmd != "" && !strings.ContainsRune(cmd, filepath.Separator) {
		for _, dir := range []string{filepath.Join(u.home, ".local", "bin"), filepath.Join(u.home, ".local", "share", "mise", "shims")} {
			if fi, err := os.Stat(filepath.Join(dir, cmd)); err == nil && !fi.IsDir() {
				return true
			}
		}
	}
	return u.r.LookPath(cmd)
}
