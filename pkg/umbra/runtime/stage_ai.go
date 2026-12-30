package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/stages"
)

const (
	mdFetchTimeout = 30 * time.Second
	mdMaxBytes     = 1 << 20
	// errTailLen is how much of a failed umbra_ai.py's output a failure keeps.
	errTailLen = 400
)

// aiAgents are the AI tools umbra_ai.py sets up.
var aiAgents = []string{"claude", "copilot", "opencode"}

// aiToolIDs are the ai-category tools among the resolved tool ids, in their order.
func aiToolIDs(cat []domain.ToolSpec, ids []string) []string {
	var out []string
	for _, id := range ids {
		if i := slices.IndexFunc(cat, func(t domain.ToolSpec) bool { return t.ID == id }); i >= 0 && cat[i].Category == "ai" {
			out = append(out, id)
		}
	}
	return out
}

// aiStage sets up the AI-Standard for the chosen AI tools and merges the person's .md files into
// their agents' files, through umbra_ai.py (D9). A source that cannot be read is an item failure;
// a missing AI directory or python3 fails the stage, which is not fatal.
func (r *stageRun) aiStage(ctx context.Context) stages.Outcome {
	var agents []string
	for _, id := range r.aiTools {
		if slices.Contains(aiAgents, id) {
			agents = append(agents, id)
		}
	}
	slices.Sort(agents)
	r.aiRec, r.aiRecSet = nil, true
	if len(agents) == 0 {
		return stages.Outcome{Skipped: true}
	}
	// Whatever happens next, the recorded AI tools this plan still has stay recorded.
	kept := slices.DeleteFunc(slices.Clone(r.prev.AITools), func(id string) bool { return !slices.Contains(agents, id) })
	r.aiRec = kept

	out := stages.Outcome{Counts: map[string]int{}}
	fail := func(err error) stages.Outcome {
		r.send("ai", "umbra_ai", "fail", err.Error())
		out.Err = err
		return out
	}
	if r.opts.DryRun {
		for _, a := range agents {
			r.send("ai", a, "dry-run", a)
		}
		out.Counts["agents"] = len(agents)
		return out
	}
	if r.e.opts.AIDir == "" {
		return fail(fmt.Errorf("the AI-Standard is not set up: there is no AI directory (see the pending entry about it)"))
	}
	if !r.cmds().LookPath("python3") && !r.cmds().LookPath("uv") {
		return fail(fmt.Errorf("neither python3 nor uv is on the PATH: the AI-Standard's setup tool needs one"))
	}

	var md []string
	for _, src := range r.mdSources {
		if !slices.Contains(agents, src.Agent) {
			f := fmt.Sprintf("%s: %s is not among the AI tools set up", src.Source, src.Agent)
			r.send("ai", src.Source, "fail", f)
			out.Failures = append(out.Failures, f)
			continue
		}
		if strings.HasPrefix(src.Source, "gist:") || strings.HasPrefix(src.Source, "repo:") {
			// The logins stage fetches it once gh is signed in.
			r.send("ai", src.Source, "skip", src.Source+" waits for the logins stage")
			continue
		}
		r.send("ai", src.Source, "start", src.Source)
		file, err := r.resolveMD(ctx, src.Source)
		if err != nil {
			r.send("ai", src.Source, "fail", err.Error())
			out.Failures = append(out.Failures, err.Error())
			continue
		}
		md = append(md, "--md", src.Agent+"="+file)
		r.send("ai", src.Source, "ok", file)
	}

	// umbra_ai.py needs the environment's Mode, which a first run records only after its stages.
	if m, err := deploy.ReadMode(r.env.StateDir); err != nil {
		return fail(err)
	} else if m == "" {
		if err := deploy.WriteMode(r.env.StateDir, r.plan.Selection.Mode); err != nil {
			return fail(err)
		}
	}

	args := append([]string{"setup", "--agents", strings.Join(agents, ","), "--yes"}, md...)
	r.send("ai", "umbra_ai", "start", strings.Join(agents, ","))
	if _, err := r.runAIPython(ctx, r.e.opts.AIDir, args...); err != nil {
		tail := errTail(err.Error())
		for _, a := range agents {
			r.send("ai", a, "fail", tail)
			out.Failures = append(out.Failures, fmt.Sprintf("%s: %s", a, tail))
		}
		return out
	}
	out.Counts["agents"] = len(agents)
	out.Counts["md_sources"] = len(md) / 2
	r.aiRec = slices.Clone(agents)
	r.send("ai", "umbra_ai", "ok", strings.Join(agents, ","))
	return out
}

// runAIPython executes aiDir/tools/umbra_ai.py using system python3 if present, or uv's managed
// Python otherwise (ADR 0067).
func (r *stageRun) runAIPython(ctx context.Context, aiDir string, scriptArgs ...string) (string, error) {
	script := filepath.Join(aiDir, "tools", "umbra_ai.py")
	if r.cmds().LookPath("python3") {
		args := append([]string{"-I", script}, scriptArgs...)
		return r.cmds().Run(ctx, "python3", args...)
	}
	if r.cmds().LookPath("uv") {
		args := append([]string{"run", "--no-project", "--directory", aiDir, "python", "-I", script}, scriptArgs...)
		return r.cmds().Run(ctx, "uv", args...)
	}
	return "", fmt.Errorf("neither python3 nor uv is on the PATH")
}

// errTail is the last errTailLen runes of s: where a failed tool says what went wrong.
func errTail(s string) string {
	s = strings.TrimSpace(s)
	if rs := []rune(s); len(rs) > errTailLen {
		return "..." + string(rs[len(rs)-errTailLen:])
	}
	return s
}

// resolveMD is the local file a source stands for: a path (a leading ~ is the home directory)
// that must exist, or an https:// URL fetched into the state dir.
func (r *stageRun) resolveMD(ctx context.Context, source string) (string, error) {
	if strings.HasPrefix(source, "https://") {
		return r.fetchMD(ctx, source)
	}
	p := source
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(r.env.HomeDir, strings.TrimPrefix(p, "~"))
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", fmt.Errorf("%s: no such file", source)
	}
	return p, nil
}

// fetchMD downloads an https source (30 s, at most 1 MiB) to <state>/setup/md/<hash>-<basename>.
func (r *stageRun) fetchMD(ctx context.Context, source string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, mdFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", fmt.Errorf("%s: %w", source, err)
	}
	client := r.e.mdHTTP
	if client == nil {
		client = &http.Client{Timeout: mdFetchTimeout}
	}
	// A redirect may not leave https: the source was asked for over a verified channel.
	c := *client
	c.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if next.URL.Scheme != "https" {
			return fmt.Errorf("redirected to a non-https address")
		}
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", source, urlErr(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("%s: %s", source, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, mdMaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("%s: %w", source, err)
	}
	if len(body) > mdMaxBytes {
		return "", fmt.Errorf("%s: larger than %d bytes", source, mdMaxBytes)
	}
	base := "source.md"
	if u, err := url.Parse(source); err == nil {
		if b := path.Base(u.Path); b != "" && b != "." && b != "/" {
			base = b
		}
	}
	sum := sha256.Sum256([]byte(source))
	dir := filepath.Join(r.env.StateDir, "setup", "md")
	file := filepath.Join(dir, hex.EncodeToString(sum[:])[:12]+"-"+base)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("%s: %w", source, err)
	}
	if err := os.WriteFile(file, body, 0o600); err != nil {
		return "", fmt.Errorf("%s: %w", source, err)
	}
	return file, nil
}

// urlErr drops the URL a *url.Error repeats: the caller names the source already.
func urlErr(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}
	return err
}
