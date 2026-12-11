package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

var (
	gistID   = regexp.MustCompile(`^[0-9A-Za-z]+$`)
	repoPart = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]*$`)
)

// loginsStage signs the person in to the tools they chose, then fetches their private .md
// sources (gist: and repo:), which need gh. It is untimed and never fails the run: what it
// cannot do is a pending line (the report prints them), and a login is skipped when its check
// says the person is signed in already.
func (r *stageRun) loginsStage(ctx context.Context) stages.Outcome {
	private := r.privateSources()
	if len(r.logins) == 0 && len(private) == 0 {
		return stages.Outcome{Skipped: true}
	}
	out := stages.Outcome{Counts: map[string]int{}}
	if r.opts.DryRun {
		for _, id := range r.logins {
			r.send("logins", id, "dry-run", id)
		}
		for _, s := range private {
			r.send("logins", s.Source, "dry-run", s.Source)
		}
		out.Counts["logins"] = len(r.logins)
		return out
	}
	cat := r.e.bundle.Tools.Tools
	for _, id := range r.logins {
		i := slices.IndexFunc(cat, func(t domain.ToolSpec) bool { return t.ID == id })
		if i < 0 || len(cat[i].Login) == 0 {
			continue // normalizeManifest refused it already
		}
		spec := cat[i]
		if !slices.Contains(r.toolIDs, id) {
			msg := id + ": not part of this setup's tools, log in after installing it"
			r.send("logins", id, "warn", msg)
			r.pending = append(r.pending, msg)
			continue
		}
		if r.loginCheck(ctx, spec) {
			r.send("logins", id, "ok", "signed in already")
			out.Counts["signed_in"]++
			continue
		}
		cmd := strings.Join(spec.Login, " ")
		if r.login == nil {
			r.send("logins", id, "pending", cmd)
			r.pending = append(r.pending, "log in: "+cmd)
			continue
		}
		r.send("logins", id, "start", cmd)
		if err := r.login(umbra.LoginStep{ID: id, Command: r.asRunUser(spec.Login)}); err != nil {
			tail := errTail(err.Error())
			r.send("logins", id, "warn", tail)
			r.pending = append(r.pending, fmt.Sprintf("log in: %s (not finished: %s)", cmd, tail))
			continue
		}
		r.send("logins", id, "ok", cmd)
		out.Counts["logged_in"]++
	}
	r.fetchPrivateSources(ctx, private, &out)
	return out
}

// asRunUser is the command line that runs cmd as the user this run is for: the command itself
// when the run is theirs already, runuser's when root handed over to them.
func (r *stageRun) asRunUser(cmd []string) []string {
	if w, ok := r.cmds().(interface {
		wrap(name string, args []string) []string
	}); ok {
		return w.wrap(cmd[0], cmd[1:])
	}
	return slices.Clone(cmd)
}

// pendUnfetched names each private source of a run that stopped before the logins stage: they
// were skipped, not fetched.
func (r *stageRun) pendUnfetched(results []umbra.StageResult) {
	i := slices.IndexFunc(results, func(s umbra.StageResult) bool { return s.Name == umbra.StageLogins })
	if i < 0 || results[i].Status != umbra.StageNotRun {
		return
	}
	for _, s := range r.mdSources {
		if isPrivateSource(s.Source) {
			r.pending = append(r.pending, s.Source+`: fetched after "gh" sign-in; run umbra setup again`)
		}
	}
}

// loginCheck is whether the tool's check says the person is signed in; a tool with no check
// never is.
func (r *stageRun) loginCheck(ctx context.Context, spec domain.ToolSpec) bool {
	if len(spec.LoginCheck) == 0 {
		return false
	}
	_, err := r.cmds().Run(ctx, spec.LoginCheck[0], spec.LoginCheck[1:]...)
	return err == nil
}

func isPrivateSource(s string) bool {
	return strings.HasPrefix(s, "gist:") || strings.HasPrefix(s, "repo:")
}

// privateSources are the .md sources only gh can fetch, for the AI tools this run sets up (the
// ai stage reports a source whose agent is not one of them).
func (r *stageRun) privateSources() []umbra.MDSource {
	var out []umbra.MDSource
	for _, s := range r.mdSources {
		if isPrivateSource(s.Source) && slices.Contains(r.aiTools, s.Agent) {
			out = append(out, s)
		}
	}
	return out
}

// ghArgs is the gh command that fetches a private source, or an error for a source that is not
// well formed (nothing from it reaches a command line).
func ghArgs(source string) ([]string, error) {
	if id, ok := strings.CutPrefix(source, "gist:"); ok {
		if !gistID.MatchString(id) {
			return nil, fmt.Errorf("not a gist id")
		}
		return []string{"api", "gists/" + id, "--jq", ".files[].content"}, nil
	}
	parts := strings.Split(strings.TrimPrefix(source, "repo:"), "/")
	if len(parts) < 3 || !repoPart.MatchString(parts[0]) || !repoPart.MatchString(parts[1]) {
		return nil, fmt.Errorf("not repo:<owner>/<repo>/<path>")
	}
	for _, p := range parts[2:] {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, "?#%\\{}") {
			return nil, fmt.Errorf("not repo:<owner>/<repo>/<path>")
		}
	}
	return []string{"api", "repos/" + parts[0] + "/" + parts[1] + "/contents/" + strings.Join(parts[2:], "/"),
		"-H", "Accept: application/vnd.github.raw"}, nil
}

// fetchPrivateSources fetches each source with gh and merges it with `umbra_ai.py md`. A source
// that cannot be fetched or merged is a pending line naming it; fetched content and the tools'
// own error text never leave this function.
func (r *stageRun) fetchPrivateSources(ctx context.Context, sources []umbra.MDSource, out *stages.Outcome) {
	if len(sources) == 0 {
		return
	}
	pend := func(src, why string) {
		r.send("logins", src, "warn", why)
		r.pending = append(r.pending, src+": "+why)
	}
	type fetch struct {
		src  umbra.MDSource
		args []string
	}
	var todo []fetch
	for _, s := range sources {
		args, err := ghArgs(s.Source)
		if err != nil {
			pend(s.Source, err.Error())
			continue
		}
		todo = append(todo, fetch{s, args})
	}
	if len(todo) == 0 {
		return
	}
	check := []string{"gh", "auth", "status"}
	if i := slices.IndexFunc(r.e.bundle.Tools.Tools, func(t domain.ToolSpec) bool { return t.ID == "gh" }); i >= 0 && len(r.e.bundle.Tools.Tools[i].LoginCheck) > 0 {
		check = r.e.bundle.Tools.Tools[i].LoginCheck
	}
	if _, err := r.cmds().Run(ctx, check[0], check[1:]...); err != nil {
		for _, f := range todo {
			pend(f.src.Source, "needs gh signed in (add gh to logins, or run `gh auth login`)")
		}
		return
	}
	aiDir := r.aiDir
	if aiDir == "" {
		aiDir = r.e.opts.AIDir
	}
	script := filepath.Join(aiDir, "tools", "umbra_ai.py")
	for _, f := range todo {
		s, args := f.src, f.args
		if aiDir == "" || !r.cmds().LookPath("python3") {
			pend(s.Source, "cannot be merged: the AI-Standard's setup tool is not available")
			continue
		}
		r.send("logins", s.Source, "start", s.Source)
		body, err := providers.RunStdout(r.cmds(), ctx, "gh", args...)
		if err != nil || strings.TrimSpace(body) == "" {
			pend(s.Source, "could not be fetched")
			continue
		}
		if len(body) > mdMaxBytes {
			pend(s.Source, fmt.Sprintf("is larger than %d bytes", mdMaxBytes))
			continue
		}
		file, err := r.writePrivateMD(ctx, s.Source, body)
		if err != nil {
			pend(s.Source, "could not be saved")
			continue
		}
		if _, err := r.cmds().Run(ctx, "python3", "-I", script, "md", s.Agent, file); err != nil {
			pend(s.Source, "could not be merged into "+s.Agent)
			continue
		}
		out.Counts["md_sources"]++
		r.send("logins", s.Source, "ok", s.Agent)
	}
}

// mdFileName is the file a source is saved as: a hash of the source and a short slug of it.
func mdFileName(source string) string {
	sum := sha256.Sum256([]byte(source))
	slug := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' {
			return c
		}
		return '-'
	}, source)
	slug = strings.TrimSuffix(slug, ".md")
	if len(slug) > 40 {
		slug = slug[:40]
	}
	return hex.EncodeToString(sum[:])[:12] + "-" + slug + ".md"
}

// writePrivateMD saves a fetched source to <state>/setup/md/ with mode 0600. When the run was
// handed to a user it is written through their runner (content on stdin, never in argv), so
// root never opens a path the user controls; otherwise it is written directly, replacing a
// symlink at the final name instead of following it.
func (r *stageRun) writePrivateMD(ctx context.Context, source, body string) (string, error) {
	dir := filepath.Join(r.env.StateDir, "setup", "md")
	file := filepath.Join(dir, mdFileName(source))
	if _, handedOver := r.cmds().(interface {
		wrap(name string, args []string) []string
	}); handedOver {
		_, err := providers.RunInput(r.cmds(), ctx, body, "sh", "-c",
			`umask 077 && mkdir -p -- "$1" && rm -f -- "$2" && cat > "$2"`, "sh", dir, file)
		if err != nil {
			return "", errNoBody
		}
		return file, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // O_EXCL refuses a symlink at file too
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(body); err != nil {
		_ = f.Close()
		return "", err
	}
	return file, f.Close()
}

var errNoBody = errors.New("the file could not be written")
