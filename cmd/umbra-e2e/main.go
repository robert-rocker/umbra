// Command umbra-e2e is the setup suite (setup v2 §8): it runs `umbra setup` from a release in
// fresh Ubuntu, Fedora and Arch containers, for each profile, records every run's report as a
// JSON line, and checks the median install time of each distro and profile against its limit.
//
//	go run ./cmd/umbra-e2e --dist DIR [--runtime auto] [--distros ubuntu,fedora,arch] [--repeat 3]
//	    [--results docs/measurements/setup.jsonl] [--baseline] [--limits minimal=60,default=90,full=200]
//
// DIR holds a release built by scripts/release-dist.sh (linux/amd64 is enough). Exit 0 with no
// findings, 1 with any, 2 for usage errors. Run it from the repository.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/e2e"
	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/manifests"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// defaultLimits: see TestDefaultLimitsAreTheBaselines.
const defaultLimits = "minimal=60,default=90,full=200"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("umbra-e2e", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dist := fl.String("dist", "", "a release directory built by scripts/release-dist.sh (required)")
	runtimeName := fl.String("runtime", "auto", "container runtime: auto, docker, podman or wslc")
	distros := fl.String("distros", "ubuntu,fedora,arch", "comma-separated distros: ubuntu, fedora, arch")
	repeat := fl.Int("repeat", 3, "runs of the default profile per distro (its median is checked)")
	results := fl.String("results", "docs/measurements/setup.jsonl", "JSON-lines file the results are appended to")
	baseline := fl.Bool("baseline", false, "report the times without checking the limits")
	limitsFlag := fl.String("limits", defaultLimits, "seconds per profile")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	limits, err := parseLimits(*limitsFlag)
	if err != nil || *dist == "" || *repeat < 1 {
		if err == nil {
			err = errors.New("--dist is required and --repeat must be at least 1")
		}
		fmt.Fprintf(stderr, "umbra-e2e: %v\n", err)
		return 2
	}
	repo, err := findRepo()
	if err != nil {
		fmt.Fprintf(stderr, "umbra-e2e: %v\n", err)
		return 2
	}
	distDir, err := filepath.Abs(*dist)
	if err != nil {
		fmt.Fprintf(stderr, "umbra-e2e: %v\n", err)
		return 2
	}
	rt, err := e2e.FindRuntime(*runtimeName, exec.LookPath)
	if err != nil {
		fmt.Fprintf(stderr, "umbra-e2e: %v\n", err)
		return 2
	}

	cases := e2e.Matrix(strings.Split(*distros, ","), *repeat)
	date, commit := time.Now().UTC().Format(time.RFC3339), gitCommit(repo)
	pulled := map[string]error{}
	var rs []e2e.Result
	for _, c := range cases {
		fmt.Fprintf(stderr, "umbra-e2e: %s %s run %d (%s)…\n", c.Distro, c.Profile, c.Run, rt.Name())
		r := e2e.Result{Date: date, Commit: commit, Runtime: rt.Name(), Distro: c.Distro, Profile: c.Profile, Run: c.Run}
		if _, done := pulled[c.Image]; !done {
			// A failed pull (a registry limit, no network) is only a warning: a local copy of
			// the image still runs. It becomes the run's environment error if the run fails too.
			if pulled[c.Image] = rt.Pull(c.Image); pulled[c.Image] != nil {
				fmt.Fprintf(stderr, "umbra-e2e: warning: %v; trying a local %s\n", pulled[c.Image], c.Image)
			}
		}
		sel, err := selectionEnv(filepath.Join(repo, "cmd", "umbra-e2e", "manifests"), c.Profile)
		if err != nil {
			fmt.Fprintf(stderr, "umbra-e2e: %v\n", err)
			return 2
		}
		runCase(rt, repo, distDir, c, sel, &r)
		if r.EnvError != "" && pulled[c.Image] != nil {
			r.EnvError = pulled[c.Image].Error() + "; then: " + r.EnvError
		}
		rs = append(rs, r)
	}

	if err := e2e.Append(*results, rs); err != nil {
		fmt.Fprintf(stderr, "umbra-e2e: %v\n", err)
		return 1
	}
	findings := e2e.Evaluate(rs, limits, *baseline)
	printTable(stdout, rs, limits, findings, *baseline)
	if len(findings) > 0 {
		return 1
	}
	return 0
}

// runCase runs one container and reads its report and its checks. No report and a failed run is
// the environment's error; a run that printed no report is Umbra's. A report without readable
// checks gets a Checks carrying the reason.
func runCase(rt e2e.Runtime, repo, dist string, c e2e.Case, extra map[string]string, r *e2e.Result) {
	out, err := os.MkdirTemp("", "umbra-e2e-")
	if err != nil {
		r.EnvError = err.Error()
		return
	}
	defer os.RemoveAll(out)
	_ = os.Chmod(out, 0o777) // the container's root writes here, under any runtime's user mapping
	name := fmt.Sprintf("%s-%s-%d", c.Distro, c.Profile, c.Run)
	env := map[string]string{"PROFILE": string(c.Profile), "NAME": name}
	for k, v := range extra {
		env[k] = v
	}
	_, runErr := rt.Run(e2e.RunSpec{
		Image: c.Image,
		Mounts: map[string]string{
			dist: "/umbra/dist",
			filepath.Join(repo, "cmd", "umbra-e2e", "manifests"): "/umbra/manifests",
			filepath.Join(repo, "cmd", "umbra-e2e", "run.sh"):    "/umbra/run.sh",
			filepath.Join(repo, "install.sh"):                    "/umbra/install.sh",
			out:                                                  "/umbra/out",
		},
		Env: env,
		Cmd: []string{"bash", "/umbra/run.sh"},
	})
	raw, readErr := os.ReadFile(filepath.Join(out, name+".json"))
	var rep umbra.SetupReport
	switch {
	case readErr != nil && runErr != nil:
		r.EnvError = runErr.Error()
	case readErr == nil && json.Unmarshal(raw, &rep) == nil && len(rep.Stages) > 0:
		r.Report = &rep
		r.Checks = readChecks(filepath.Join(out, name+".checks.json"))
	default:
		msg, _ := os.ReadFile(filepath.Join(out, name+".err"))
		r.SetupError = strings.TrimSpace(string(msg))
		if r.SetupError == "" {
			r.SetupError = "umbra setup printed no report"
		}
	}
}

// selectionEnv is the profile's selection as run.sh's environment: TOOLS, the commands of the
// tools the manifest installs (the resolution `umbra setup` uses, personal Mode), and AGENTS,
// "1" when the manifest asks for the Orchestrator.
func selectionEnv(manifestDir string, p umbra.Profile) (map[string]string, error) {
	m, err := setupfile.Load(filepath.Join(manifestDir, string(p)+".json"))
	if err != nil {
		return nil, err
	}
	var cat domain.ToolCatalog
	var mode domain.ModeManifest
	for file, dst := range map[string]any{"tools.json": &cat, "modes/personal.json": &mode} {
		raw, err := manifests.FS.ReadFile(file)
		if err == nil {
			err = json.Unmarshal(raw, dst)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	ids, err := domain.SetupTools(cat, mode, m)
	if err != nil {
		return nil, fmt.Errorf("%s profile: %w", p, err)
	}
	var cmds []string
	for _, t := range cat.Tools {
		if slices.Contains(ids, t.ID) && t.Command != "" {
			cmds = append(cmds, t.Command)
		}
	}
	agents := "0"
	if m.Agents.Orchestrator && !m.Agents.Later {
		agents = "1"
	}
	shell := string(m.Shell.Name)
	if shell == "" {
		shell = string(umbra.ShellFish)
	}
	return map[string]string{"TOOLS": strings.Join(cmds, " "), "AGENTS": agents, "SHELL": shell}, nil
}

// readChecks reads run.sh's checks file; one that is absent or unparsable is a Checks carrying
// the reason, so the run is not silently green.
func readChecks(path string) *e2e.Checks {
	raw, err := os.ReadFile(path)
	if err != nil {
		return &e2e.Checks{Error: "no checks file: " + err.Error()}
	}
	var c e2e.Checks
	if err := json.Unmarshal(raw, &c); err != nil {
		return &e2e.Checks{Error: "unreadable checks file: " + err.Error()}
	}
	return &c
}

func printTable(w io.Writer, rs []e2e.Result, limits map[umbra.Profile]float64, fs []e2e.Finding, baseline bool) {
	verdict := map[string]string{}
	for _, f := range fs {
		k := f.Distro + "/" + string(f.Profile)
		if verdict[k] == "" || f.Kind == "env" {
			verdict[k] = f.Kind
		}
	}
	fmt.Fprintf(w, "%-8s %-8s %5s %9s %7s  %s\n", "distro", "profile", "runs", "median s", "limit", "verdict")
	for _, g := range e2e.Groups(rs) {
		med := "-"
		if g.HasTime {
			med = strconv.FormatFloat(g.Median, 'f', 1, 64)
		}
		v := verdict[g.Distro+"/"+string(g.Profile)]
		switch {
		case v != "":
		case baseline:
			v = "baseline"
		default:
			v = "ok"
		}
		fmt.Fprintf(w, "%-8s %-8s %5d %9s %7.0f  %s\n", g.Distro, g.Profile, g.Runs, med, limits[g.Profile], v)
	}
	for _, f := range fs {
		if f.Detail != "" {
			fmt.Fprintf(w, "  %s %s %s: %s\n", f.Kind, f.Distro, f.Profile, f.Detail)
		}
	}
	for _, r := range rs {
		if r.Report == nil {
			continue
		}
		for _, s := range r.Report.Stages {
			for _, f := range s.Failures {
				fmt.Fprintf(w, "  failed %s %s run %d, %s: %s\n", r.Distro, r.Profile, r.Run, s.Name, f)
			}
		}
	}
}

func parseLimits(raw string) (map[umbra.Profile]float64, error) {
	out := map[umbra.Profile]float64{}
	for _, part := range strings.Split(raw, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		p, err := umbra.ParseProfile(k)
		if !ok || k == "" || err != nil {
			return nil, fmt.Errorf("--limits: %q is not profile=seconds", part)
		}
		s, err := strconv.ParseFloat(v, 64)
		if err != nil || s <= 0 {
			return nil, fmt.Errorf("--limits: %q is not profile=seconds", part)
		}
		out[p] = s
	}
	return out, nil
}

// findRepo walks up from the working directory to the repository root.
func findRepo() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "cmd", "umbra-e2e", "run.sh")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run it from the umbra repository (no cmd/umbra-e2e/run.sh above here)")
		}
		dir = parent
	}
}

func gitCommit(repo string) string {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
