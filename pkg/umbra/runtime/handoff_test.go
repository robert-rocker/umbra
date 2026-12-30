package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

func (s rootSetup) dropIn() string {
	return filepath.Join(s.root, "etc", "sudoers.d", "zz-umbra-setup-robert")
}

func (s rootSetup) account() sysuser.Account {
	return sysuser.Account{Name: "robert", Home: s.home, UID: os.Getuid(), GID: os.Getgid()}
}

// in is a handoff of robert in personal Mode after root's detect and user.
func (s rootSetup) in() handoffIn {
	return handoffIn{acct: s.account(), manifest: withRobert(), mode: umbra.ModePersonal, secrets: robertSecrets, stages: rootStages}
}

var rootStages = []umbra.StageResult{
	{Name: umbra.StageDetect, Status: umbra.StageOK},
	{Name: umbra.StageUser, Status: umbra.StageOK, Timed: true, Counts: map[string]int{"created": 1}},
}

func TestHandoffMergesTheChildsReport(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageDetect, umbra.StageUser,
		umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents)}
	s := newRootSetup(t, r, nil)
	dropInDuringChild := false
	r.onRunuser = func() { _, err := os.Stat(s.dropIn()); dropInDuringChild = err == nil }
	var events []umbra.Event
	m := withRobert()
	m.Logins = []string{"gh", "claude"}
	m.AI.Tools = []string{"claude"}
	// A tool only the user has: the doctor must look on the user's PATH, not root's.
	if err := os.MkdirAll(filepath.Join(s.home, ".local", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.home, ".local", "bin", "mise"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Root's PATH has no mise.
	rootProbe := ubuntu
	rootProbe.bins = map[string]bool{"apt-get": true, "git": true}
	s.eng.probe = rootProbe
	var steps []umbra.LoginStep
	login := func(st umbra.LoginStep) error { steps = append(steps, st); return nil }
	rep, err := s.eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Login: login}, func(ev umbra.Event) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}

	var names []umbra.StageName
	for _, st := range rep.Stages {
		names = append(names, st.Name)
	}
	want := []umbra.StageName{umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents, umbra.StageLogins, umbra.StageReport}
	if !slices.Equal(names, want) {
		t.Fatalf("stages = %v, want %v", names, want)
	}
	for _, st := range rep.Stages {
		fromChild := st.Counts["child"] == 1
		isChild := stageRank(st.Name) > stageRank(umbra.StageUser) && stageRank(st.Name) <= stageRank(umbra.StageAgents)
		if fromChild != isChild {
			t.Errorf("%s: counts %v, wrong side", st.Name, st.Counts)
		}
	}
	if !rep.OK || rep.Mode != umbra.ModePersonal || rep.Seconds < 12 {
		t.Fatalf("report = %+v", rep)
	}
	for _, msg := range []string{"fd", "3 changed, 0 unchanged"} {
		if !slices.ContainsFunc(events, func(ev umbra.Event) bool { return ev.Message == msg }) {
			t.Errorf("event %q not re-emitted: %+v", msg, events)
		}
	}

	i := slices.IndexFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "runuser ") })
	if i < 0 {
		t.Fatalf("no child: %v", r.calls)
	}
	// Logins and report run here, after the child, and every command goes through asUser.
	asRobert := "runuser -u robert -- env -i HOME=" + s.home + " USER=robert PATH=" + s.home +
		"/.local/bin:" + s.home + "/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin "
	if rep.Doctor == nil {
		t.Error("the report stage did not attach the doctor")
	}
	if len(steps) != 1 || steps[0].ID != "claude" {
		t.Fatalf("login steps = %+v, want claude only", steps)
	}
	if got := strings.Join(steps[0].Command, " "); !strings.HasPrefix(got, strings.TrimSpace(asRobert)) || !strings.HasSuffix(got, " claude auth login") {
		t.Errorf("the login runs as root: %s", got)
	}
	sawMise := false
	if rep.Doctor != nil {
		for _, c := range rep.Doctor.Checks {
			if c.Name == "mise" {
				sawMise = strings.Contains(c.Message, "available")
			}
		}
	}
	if !sawMise {
		t.Errorf("the doctor did not see the user's mise: %+v", rep.Doctor)
	}
	if !slices.Contains(r.calls[i+1:], asRobert+"gh auth status") {
		t.Errorf("gh was not checked as robert after the child: %v", r.calls[i+1:])
	}
	for j, c := range r.calls {
		if (strings.HasPrefix(c, "gh ") || strings.HasPrefix(c, "claude ")) || (strings.Contains(c, "gh auth") && !strings.HasPrefix(c, asRobert)) {
			t.Errorf("call %d ran as root: %q", j, c)
		}
	}
	i = slices.IndexFunc(r.calls, func(c string) bool { return strings.Contains(c, "--handoff-child") })
	if n := slices.Index(r.calls, "runuser -u robert -- sudo -n true"); n < 0 || n > i {
		t.Fatalf("the grant was not tried before the child: %v", r.calls)
	}
	h := s.home
	wantArgv := "runuser -u robert -- env -i HOME=" + h + " USER=robert LOGNAME=robert PATH=" + h + "/.local/bin:" + h + "/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin " +
		h + "/.local/bin/umbra setup --manifest " + filepath.Join(h, ".config", "umbra", "manifest.json") +
		" --events --until agents --secrets-stdin --handoff-child --mode personal"
	if r.calls[i] != wantArgv {
		t.Fatalf("child argv:\n got %s\nwant %s", r.calls[i], wantArgv)
	}
	var sec map[string]string
	if err := json.Unmarshal([]byte(r.stdin[i]), &sec); err != nil || sec["jira_token"] != "jira-tok-123" || sec["jira_email"] != "robert@example.com" {
		t.Fatalf("child stdin = %q (%v)", r.stdin[i], err)
	}
	if strings.Contains(r.stdin[i], "pw-XYZ") || !strings.HasSuffix(r.stdin[i], "\n") || strings.Count(r.stdin[i], "\n") != 1 {
		t.Fatalf("child stdin = %q", r.stdin[i])
	}
	if !dropInDuringChild {
		t.Fatal("the child ran without the setup drop-in")
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left after the run: %v", err)
	}

	// The child's manifest and handoff, and the merged report, are in robert's dirs.
	if m, err := os.ReadFile(filepath.Join(h, ".config", "umbra", "manifest.json")); err != nil || !strings.Contains(string(m), `"robert"`) {
		t.Fatalf("manifest for the child: %s %v", m, err)
	}
	var ho umbra.StageResult
	raw, err := os.ReadFile(filepath.Join(h, ".local", "state", "umbra", "setup", "handoff.json"))
	if err != nil || json.Unmarshal(raw, &ho) != nil || ho.Name != umbra.StageUser || ho.Status != umbra.StageOK {
		t.Fatalf("handoff.json = %s %v", raw, err)
	}
	var onDisk umbra.SetupReport
	raw, err = os.ReadFile(filepath.Join(h, ".local", "state", "umbra", "setup", "report.json"))
	if err != nil || json.Unmarshal(raw, &onDisk) != nil || len(onDisk.Stages) != len(want) {
		t.Fatalf("report.json = %s %v", raw, err)
	}
}

// A plain re-run repairs: the child runs every stage again. Only --resume skips the ones it
// finished (D24).
func TestHandoffPassesResumeToTheChildOnlyWhenAsked(t *testing.T) {
	for _, resume := range []bool{false, true} {
		r := &rootRunner{child: childOutput(t, umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents)}
		s := newRootSetup(t, r, nil)
		in := s.in()
		in.resume = resume
		if _, err := s.eng.handoff(context.Background(), in, nil); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "runuser ") && strings.Contains(c, "--handoff-child") })
		if i < 0 {
			t.Fatalf("no child: %v", r.calls)
		}
		if got := slices.Contains(strings.Fields(r.calls[i]), "--resume"); got != resume {
			t.Errorf("resume %v: the child's argv has --resume = %v: %s", resume, got, r.calls[i])
		}
	}
}

// The grant is for the child: the logins and the report, run as the user after it, never have
// passwordless sudo.
func TestHandoffRevokesSudoBeforeTheStagesAfterTheChild(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents)}
	s := newRootSetup(t, r, nil)
	userCmds, withGrant := 0, 0
	r.onUserCmd = func() {
		userCmds++
		if _, err := os.Stat(s.dropIn()); err == nil {
			withGrant++
		}
	}
	in := s.in()
	in.manifest.Logins = []string{"gh"}
	in.run = &stageRun{logins: []string{"gh"}, toolIDs: []string{"gh"}}
	if _, err := s.eng.handoff(context.Background(), in, nil); err != nil {
		t.Fatal(err)
	}
	if userCmds == 0 {
		t.Fatalf("no command ran as the user after the child: %v", r.calls)
	}
	if withGrant > 0 {
		t.Errorf("%d of %d commands after the child ran with the sudo grant in place", withGrant, userCmds)
	}
}

func TestHandoffRevokesSudoWhenTheChildFails(t *testing.T) {
	r := &rootRunner{child: "umbra setup: something\numbra setup: mise: network unreachable\n", childErr: errors.New("runuser: exit status 1")}
	s := newRootSetup(t, r, nil)
	_, err := s.eng.handoff(context.Background(), s.in(), nil)
	if err == nil || !strings.Contains(err.Error(), "mise: network unreachable") {
		t.Fatalf("err = %v, want the child's last line", err)
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left: %v", err)
	}
}

func TestHandoffChecksTheGrantBeforeTheChild(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase), noGrant: true}
	s := newRootSetup(t, r, nil)
	_, err := s.eng.handoff(context.Background(), s.in(), nil)
	if err == nil || !strings.Contains(err.Error(), "sudo still asks robert") {
		t.Fatalf("err = %v, want the sudo rule to look for", err)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.Contains(c, "--handoff-child") }) {
		t.Fatalf("the child ran without a working sudo: %v", r.calls)
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left: %v", err)
	}
}

func TestHandoffRevokesSudoWhenTheChildPanics(t *testing.T) {
	r := &rootRunner{panics: true}
	s := newRootSetup(t, r, nil)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("want the panic")
			}
		}()
		_, _ = s.eng.handoff(context.Background(), s.in(), nil)
	}()
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "runuser ") }) {
		t.Fatalf("the child never ran: %v", r.calls)
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left after a panic: %v", err)
	}
}

func TestAsUserWrapsEveryCommand(t *testing.T) {
	r := &rootRunner{}
	u := asUser(r, "umbra", "/home/umbra")
	if _, err := u.Run(context.Background(), "gh", "auth", "status"); err != nil {
		t.Fatal(err)
	}
	if _, err := providers.RunInput(u, context.Background(), "tok", "tee", "/x"); err != nil {
		t.Fatal(err)
	}
	want := "runuser -u umbra -- env -i HOME=/home/umbra USER=umbra PATH=/home/umbra/.local/bin:/home/umbra/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin "
	if len(r.calls) != 2 || r.calls[0] != want+"gh auth status" || r.calls[1] != want+"tee /x" || r.stdin[1] != "tok" {
		t.Fatalf("calls = %q stdin = %q", r.calls, r.stdin)
	}
}

func TestPasswordNeverInReportOrEvents(t *testing.T) {
	check := func(name string, r *rootRunner) {
		t.Helper()
		s := newRootSetup(t, r, nil)
		var events []string
		rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, func(ev umbra.Event) {
			raw, _ := json.Marshal(ev)
			events = append(events, string(raw))
		})
		raw, _ := json.Marshal(rep)
		all := string(raw) + strings.Join(events, "\n")
		if err != nil {
			all += err.Error()
		}
		for _, c := range r.calls {
			all += c
		}
		if strings.Contains(all, "pw-XYZ") {
			t.Fatalf("%s: the password leaked:\n%s", name, all)
		}
		for _, p := range []string{filepath.Join(s.state, "setup", "report.json"), filepath.Join(s.home, ".local", "state", "umbra", "setup", "report.json")} {
			if raw, err := os.ReadFile(p); err == nil && strings.Contains(string(raw), "pw-XYZ") {
				t.Fatalf("%s: the password is in %s", name, p)
			}
		}
	}
	check("ok", &rootRunner{child: childOutput(t, umbra.StageBase, umbra.StageTools, umbra.StageConfig)})
	check("chpasswd fails", &rootRunner{fail: map[string]bool{"chpasswd": true}})
}

func TestHandoffRevokesSudoWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &rootRunner{childErr: context.Canceled}
	r.onRunuser = cancel
	s := newRootSetup(t, r, nil)
	if _, err := s.eng.handoff(ctx, s.in(), nil); err == nil {
		t.Fatal("want an error from a cancelled child")
	}
	if r.ctx == nil || r.ctx.Err() == nil {
		t.Fatal("the child did not run with the handoff's context")
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left after a cancel: %v", err)
	}
}

// breakRevoke makes the drop-in a non-empty directory while the child runs: revoke cannot
// remove it.
func breakRevoke(t *testing.T, s rootSetup) func() {
	return func() {
		if err := os.Remove(s.dropIn()); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(s.dropIn(), "x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHandoffNeverHidesARevokeFailure(t *testing.T) {
	// The child failed too: both errors are returned.
	r := &rootRunner{child: "umbra setup: boom\n", childErr: errors.New("exit status 1")}
	s := newRootSetup(t, r, nil)
	r.onRunuser = breakRevoke(t, s)
	_, err := s.eng.handoff(context.Background(), s.in(), nil)
	if err == nil || !strings.Contains(err.Error(), "boom") || !strings.Contains(err.Error(), "revoke") {
		t.Fatalf("err = %v, want the child's and the revoke's", err)
	}

	// The child succeeded: the revoke failure is the error.
	r = &rootRunner{child: childOutput(t, umbra.StageBase)}
	s = newRootSetup(t, r, nil)
	r.onRunuser = breakRevoke(t, s)
	if _, err := s.eng.handoff(context.Background(), s.in(), nil); err == nil || !strings.Contains(err.Error(), "revoke") {
		t.Fatalf("err = %v, want the revoke failure", err)
	}
}

// streamRunner streams the child's output a line at a time, and records whether the first
// event had reached emit before the child returned.
type streamRunner struct {
	*rootRunner
	emitted       *bool
	beforeReturn  bool
	streamedStdin string
}

func (s *streamRunner) RunStream(ctx context.Context, stdin string, onLine func(string), name string, args ...string) error {
	s.calls = append(s.calls, name+" "+strings.Join(args, " "))
	s.streamedStdin = stdin
	for _, line := range strings.SplitAfter(s.child, "\n") {
		if line != "" {
			onLine(strings.TrimSuffix(line, "\n"))
		}
	}
	s.beforeReturn = *s.emitted
	return nil
}

func TestHandoffStreamsTheChildsEvents(t *testing.T) {
	emitted := false
	r := &streamRunner{rootRunner: &rootRunner{child: childOutput(t, umbra.StageBase)}, emitted: &emitted}
	s := newRootSetup(t, r.rootRunner, nil)
	s.eng.runner = r
	rep, err := s.eng.handoff(context.Background(), s.in(), func(umbra.Event) { emitted = true })
	if err != nil {
		t.Fatal(err)
	}
	if !r.beforeReturn {
		t.Fatal("the events reached emit only after the child returned")
	}
	if stageStatus(rep)[umbra.StageBase] != umbra.StageOK || !strings.Contains(r.streamedStdin, "jira-tok-123") || strings.Contains(r.streamedStdin, "pw-XYZ") {
		t.Fatalf("report = %+v, stdin = %q", rep, r.streamedStdin)
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left: %v", err)
	}
}

func TestHandoffWritesFetchedSourcesAsTheUser(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageDetect, umbra.StageUser,
		umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents),
		userOut: "# BODY\n"}
	s := newRootSetup(t, r, nil)
	m := withRobert()
	m.AI.Tools = []string{"claude"}
	m.AI.MDSources = []umbra.MDSource{{Source: "gist:abc123", Agent: "claude"}}
	rep, err := s.eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Pending) != 0 {
		t.Fatalf("pending = %q", rep.Pending)
	}
	w := slices.IndexFunc(r.calls, func(c string) bool {
		return strings.HasPrefix(c, "runuser -u robert -- ") && strings.Contains(c, " sh -c ") && strings.Contains(c, "umask 077")
	})
	if w < 0 {
		t.Fatalf("the file was not written through the user's runner: %v", r.calls)
	}
	if r.stdin[w] != "# BODY\n" {
		t.Fatalf("stdin = %q, want the body", r.stdin[w])
	}
	if strings.Contains(r.calls[w], "BODY") {
		t.Fatalf("the body is in argv: %q", r.calls[w])
	}
	if _, err := os.Stat(filepath.Join(s.home, ".local", "state", "umbra", "setup", "md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("root wrote under the user's state dir: %v", err)
	}
}

// noRunuser is a user's runner on a system without runuser.
type noRunuser struct{ flakyRunner }

func (n *noRunuser) LookPath(c string) bool { return c != "runuser" }

// A resumed run skips the finished user stage, so the handoff itself makes sure runuser is there
// (--until user, then --resume on a Fedora without util-linux).
func TestHandoffEnsuresRunuserWhenTheUserStageIsSkipped(t *testing.T) {
	isInstall := func(c string) bool { return strings.HasSuffix(c, "install -y --no-install-recommends util-linux") }
	isRunuser := func(c string) bool { return strings.HasPrefix(c, "runuser ") }
	r := &rootRunner{missing: map[string]bool{"runuser": true}, child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Until: umbra.StageUser}, nil); err != nil {
		t.Fatal(err)
	}
	if got := filterCalls(r.calls, isInstall); len(got) != 0 {
		t.Fatalf("--until user installed %v", got)
	}
	r.calls = nil
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Resume: true}, nil); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "useradd") }) {
		t.Fatalf("the user stage ran again on --resume: %v", r.calls)
	}
	in, ru := slices.IndexFunc(r.calls, isInstall), slices.IndexFunc(r.calls, isRunuser)
	if in < 0 || ru < 0 || in > ru {
		t.Fatalf("util-linux install at %d, runuser at %d: %v", in, ru, r.calls)
	}

	// A user's run (no handoff) asks for neither, dry run or not.
	for _, dry := range []bool{false, true} {
		u := &noRunuser{}
		tmp := t.TempDir()
		probe := ubuntu
		probe.user = true
		probe.env = map[string]string{"USER": "robert"}
		eng := newTestEngine(t, probe, u, tmp, filepath.Join(tmp, "state"))
		if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, DryRun: dry}, nil); err != nil {
			t.Fatal(err)
		}
		if got := filterCalls(u.calls, func(c string) bool { return isInstall(c) || isRunuser(c) }); len(got) != 0 {
			t.Fatalf("dry=%v: a user's run asked for %v", dry, got)
		}
	}
}
