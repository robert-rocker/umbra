package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"

	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// setupStageNames are the stages --until accepts.
var setupStageNames = []umbra.StageName{
	umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools,
	umbra.StageConfig, umbra.StageAI, umbra.StageAgents, umbra.StageLogins, umbra.StageReport,
}

// ttyAvailable is the terminal check (a seam for tests).
var ttyAvailable = ttyOK

// tuiName is the interactive front end's file name.
func tuiName() string {
	if goruntime.GOOS == "windows" {
		return "umbra-tui.exe"
	}
	return "umbra-tui"
}

// openTUI finds umbra-tui, next to the running binary (symlinks resolved) first, then on PATH.
// It reports false without a terminal to ask the questions on.
func openTUI(look func(string) (string, error), ttyOK func() bool) (string, bool) {
	if !ttyOK() {
		return "", false
	}
	name := tuiName()
	if exe, err := executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		next := filepath.Join(filepath.Dir(exe), name)
		if fi, err := os.Stat(next); err == nil && fi.Mode().IsRegular() && (goruntime.GOOS == "windows" || fi.Mode()&0o111 != 0) {
			return next, true
		}
	}
	if p, err := look(name); err == nil && p != "" {
		return p, true
	}
	return "", false
}

// tuiPassthrough are the flags `umbra setup` hands to `umbra-tui setup`, in this order: none
// is secret (the TUI asks for passwords itself), and the stdin ones are never among them.
var tuiPassthrough = []string{"resume", "dry-run", "until", "mode", "theme", "prompt", "from-windows", "distro-name", "manifest-dir", "home-dir", "state-dir"}

// hiddenSetupFlag, pauseOnExitFlag, fromWindowsFlag and distroNameFlag are left out of
// `umbra setup -h`: only Umbra passes them across handoffs and RunOnce restarts.
const (
	hiddenSetupFlag = "handoff-child"
	pauseOnExitFlag = "pause-on-exit"
	fromWindowsFlag = "from-windows"
	distroNameFlag  = "distro-name"
)

// setupUsage is flag's default usage without the hidden flags.
func setupUsage(fl *flag.FlagSet) {
	shown := flag.NewFlagSet(fl.Name(), flag.ContinueOnError)
	shown.SetOutput(fl.Output())
	fl.VisitAll(func(f *flag.Flag) {
		if f.Name != hiddenSetupFlag && f.Name != pauseOnExitFlag && f.Name != fromWindowsFlag && f.Name != distroNameFlag {
			shown.Var(f.Value, f.Name, f.Usage)
			shown.Lookup(f.Name).DefValue = f.DefValue
		}
	})
	fmt.Fprintf(fl.Output(), "Usage of %s:\n", fl.Name())
	shown.PrintDefaults()
}

// runSetup runs `umbra setup`: the stages for a manifest (setup v2). Exit 0 when the report is
// OK, 1 when a stage failed or the engine refused, 2 for usage errors and a bad manifest.
func runSetup(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fl := flag.NewFlagSet("setup", flag.ContinueOnError)
	fl.SetOutput(stderr)

	manifestPath := fl.String("manifest", "", "the setup manifest (default: <config dir>/manifest.json)")
	modeFlag := fl.String("mode", "", "personal or work, for an environment with no Mode yet; must match a recorded one")
	resume := fl.Bool("resume", false, "skip the stages the last run finished")
	dryRun := fl.Bool("dry-run", false, "show what would run without installing or writing anything")
	cf := bindCommonFlags(fl, false, true)
	jsonOut := cf.jsonOut
	passwordStdin := fl.Bool("password-stdin", false, "read the new user's password from the first line of stdin")
	secretsStdin := fl.Bool("secrets-stdin", false, `read {"jira_token":…,"jira_email":…} from the first line of stdin`)
	events := fl.Bool("events", false, `print {"event":…} JSON lines while running, then {"report":…}`)
	themeFlag := fl.String("theme", "", "theme variant (umbra, void or lux); unattended it overrides the manifest's, with the TUI it is preselected")
	promptFlag := fl.String("prompt", "", "prompt style (eclipse, zen, capsule or orbit); unattended it overrides the manifest's, with the TUI it is preselected")
	until := fl.String("until", "", "stop after this stage; the later ones are not run")
	distro := fl.String("distro", "", "Windows: the WSL distro, ubuntu, fedora or arch; set up without the TUI")
	distroCustomName := fl.String("name", "", "Windows: custom name for a new WSL distro (requires WSL 2.4.4+)")
	noTerminal := fl.Bool("no-terminal", false, "Windows: skip the Nerd Font and the Windows Terminal profile")
	fromWindows := fl.Bool(fromWindowsFlag, false, "")
	distroName := fl.String(distroNameFlag, "", "")
	// --handoff-child marks the run a root run hands off to (runuser … umbra setup); only that
	// parent passes it, so it is hidden from -h and the completions.
	handoffChild := fl.Bool(hiddenSetupFlag, false, "")
	// --pause-on-exit (Windows) is what the RunOnce command passes: that console closes when
	// umbra.exe exits, so a failure waits for Enter. Hidden like --handoff-child.
	pauseOnExit := fl.Bool(pauseOnExitFlag, false, "")
	fl.Usage = func() { setupUsage(fl) }

	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() > 0 {
		fmt.Fprintf(stderr, "umbra setup: unexpected argument %q\n", fl.Arg(0))
		return 2
	}
	var mode umbra.Mode
	if *modeFlag != "" {
		m, err := umbra.ParseMode(*modeFlag)
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			return 2
		}
		mode = m
	}
	var theme umbra.ThemeVariant
	if *themeFlag != "" {
		t, err := umbra.ParseThemeVariant(*themeFlag)
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: --theme: %v\n", err)
			return 2
		}
		theme = t
	}
	var prompt umbra.PromptStyle
	if *promptFlag != "" {
		p, err := umbra.ParsePromptStyle(*promptFlag)
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: --prompt: %v\n", err)
			return 2
		}
		prompt = p
	}
	set := map[string]string{}
	fl.Visit(func(f *flag.Flag) { set[f.Name] = f.Value.String() })
	if isWindows() {
		for _, name := range linuxOnlySetupFlags {
			if _, given := set[name]; given {
				fmt.Fprintf(stderr, "umbra setup: --%s is not for Windows: setup in the distro does not get it\n", name)
				return 2
			}
		}
		self, _ := executable()
		opts := cf.options()
		opts.SelfPath = self
		opts.AIDir = runtime.FindAIDir(getenv, self)
		rc := runWindowsSetup(windowsSetupFlags{distro: *distro, name: *distroCustomName, manifest: *manifestPath, theme: theme, prompt: prompt,
			resume: *resume, noTerminal: *noTerminal, json: *jsonOut, passwordStdin: *passwordStdin, opts: opts}, stdout, stderr, newEng)
		if *pauseOnExit && rc != 0 {
			fmt.Fprintf(stderr, "\numbra setup exited with code %d. Press Enter to close this window.\n", rc)
			readLine(stdin)
		}
		return rc
	}
	for _, name := range windowsOnlySetupFlags {
		if _, given := set[name]; given {
			fmt.Fprintf(stderr, "umbra setup: --%s is only for Windows\n", name)
			return 2
		}
	}
	if *events && *jsonOut {
		fmt.Fprintln(stderr, "umbra setup: --events and --json both choose the output: pass one")
		return 2
	}
	if *until != "" && !slices.Contains(setupStageNames, umbra.StageName(*until)) {
		fmt.Fprintf(stderr, "umbra setup: --until %q: not a stage (%v)\n", *until, setupStageNames)
		return 2
	}
	// With a terminal and no manifest, events, JSON or stdin secrets, the TUI asks the questions.
	if *manifestPath == "" && !*events && !*jsonOut && !*passwordStdin && !*secretsStdin {
		if tui, ok := openTUI(lookPath, ttyAvailable); ok {
			argv := []string{"umbra-tui", "setup"}
			for _, name := range tuiPassthrough {
				v, given := set[name]
				switch {
				case !given:
				case name == "resume" || name == "dry-run" || name == "from-windows":
					if v == "true" {
						argv = append(argv, "--"+name)
					}
				case name == "theme":
					argv = append(argv, "--theme", string(theme))
				case name == "prompt":
					argv = append(argv, "--prompt", string(prompt))
				default:
					argv = append(argv, "--"+name, v)
				}
			}
			if _, given := set["prompt"]; !given {
				if ep := strings.TrimSpace(getenv("UMBRA_PROMPT")); ep != "" {
					if p, err := umbra.ParsePromptStyle(ep); err == nil {
						argv = append(argv, "--prompt", string(p))
					}
				}
			}
			if _, given := set[fromWindowsFlag]; !given && getenv("UMBRA_FROM_WINDOWS") == "1" {
				argv = append(argv, "--"+fromWindowsFlag)
			}
			if _, given := set[distroNameFlag]; !given {
				if dn := strings.TrimSpace(getenv("UMBRA_DISTRO_NAME")); dn != "" {
					argv = append(argv, "--"+distroNameFlag, dn)
				}
			}
			rc, err := execProgram(tui, argv)
			if err != nil {
				fmt.Fprintf(stderr, "umbra setup: %v\n", err)
				return 1
			}
			return rc
		}
	}
	// Suppress unused when running unattended without TUI.
	_, _ = *fromWindows, *distroName

	var secrets umbra.SetupSecrets
	switch {
	case *passwordStdin && *secretsStdin:
		fmt.Fprintln(stderr, "umbra setup: --password-stdin and --secrets-stdin both read stdin: pass one")
		return 2
	case *passwordStdin:
		pw := readLine(stdin)
		if pw == "" {
			fmt.Fprintln(stderr, "umbra setup: --password-stdin read an empty password")
			return 2
		}
		secrets.UserPassword = pw
	case *secretsStdin:
		var in struct {
			JiraToken string `json:"jira_token"`
			JiraEmail string `json:"jira_email"`
		}
		// The error never quotes the line: it holds a token.
		if err := json.Unmarshal([]byte(readLine(stdin)), &in); err != nil {
			fmt.Fprintln(stderr, `umbra setup: --secrets-stdin wants one JSON line, {"jira_token":…,"jira_email":…}`)
			return 2
		}
		secrets.JiraToken, secrets.JiraEmail = in.JiraToken, in.JiraEmail
	}

	self, _ := executable()
	opts := cf.options()
	opts.SelfPath = self
	opts.AIDir = runtime.FindAIDir(getenv, self)
	eng, err := newEng(opts)
	if err != nil {
		fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		return 1
	}
	path := *manifestPath
	if path == "" {
		env, err := eng.Detect()
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
			return 1
		}
		path = setupfile.DefaultPath(env)
	}
	m, err := setupfile.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(stderr, "umbra setup: no manifest at %s: pass --manifest, write one (docs/plans/setup-v2-design.md §6.2), "+
			"or run it in a terminal with umbra-tui next to umbra or on PATH to answer the questions\n", path)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		return 2
	}

	if theme != "" {
		m.Theme = theme
	}
	if prompt != "" {
		m.Prompt = prompt
	}

	var emit umbra.EventHandler
	switch {
	case *events:
		emit = func(ev umbra.Event) { writeJSONLine(stdout, map[string]umbra.Event{"event": ev}) }
	case !*jsonOut:
		emit = func(ev umbra.Event) {
			if ev.Status == "start" || ev.Phase == "stage" {
				return
			}
			fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", strings.ToUpper(ev.Status), ev.Phase, ev.ActionID, ev.Message)
		}
	}
	if *dryRun && !*events && !*jsonOut {
		// A plan that cannot be built falls through: Setup reports the same error.
		if plan, perr := eng.PlanSetup(m, umbra.SetupOptions{Mode: mode, Until: umbra.StageName(*until)}); perr == nil {
			printSetupPlan(stdout, plan)
		}
	}
	rep, err := eng.Setup(m, umbra.SetupOptions{Mode: mode, DryRun: *dryRun, Resume: *resume, Secrets: secrets,
		Events: *events, Until: umbra.StageName(*until), HandoffChild: *handoffChild}, emit)
	if len(rep.Stages) == 0 {
		// Refused before any stage ran (no Mode, a tool the manifest cannot have, …).
		var me *runtime.ManifestError
		if errors.As(err, &me) {
			fmt.Fprintf(stderr, "umbra setup: %s: %v\n", path, err)
			return 2
		}
		fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		return 1
	}
	if *events {
		writeJSONLine(stdout, map[string]umbra.SetupReport{"report": rep})
	} else if *jsonOut {
		if rc := writeJSON(stdout, stderr, rep); rc != 0 {
			return rc
		}
	} else {
		printSetupReport(stdout, rep, *dryRun)
	}
	if err != nil || !rep.OK {
		if err != nil {
			fmt.Fprintf(stderr, "umbra setup: %v\n", err)
		}
		return 1
	}
	return 0
}

// printSetupPlan prints the plan as `<stage>: + item`, `- item` and `~ item` lines.
func printSetupPlan(w io.Writer, plan umbra.SetupPlan) {
	sign := map[string]string{"add": "+", "remove": "-", "change": "~"}
	fmt.Fprintln(w, "\nPlan")
	for _, st := range plan.Stages {
		for _, c := range st.Changes {
			line := fmt.Sprintf("%s: %s %s", st.Name, sign[c.Kind], c.Item)
			if c.Detail != "" {
				line += " (" + c.Detail + ")"
			}
			fmt.Fprintln(w, line)
		}
	}
}

func printSetupReport(w io.Writer, rep umbra.SetupReport, dryRun bool) {
	fmt.Fprintf(w, "\nSetup (%s Mode, %s profile)%s\n", rep.Mode, rep.Manifest.Profile, map[bool]string{true: " — dry run", false: ""}[dryRun])
	for _, s := range rep.Stages {
		fmt.Fprintf(w, "  %-8s %-8s %6.1fs\n", s.Name, s.Status, s.Seconds)
		for _, f := range s.Failures {
			fmt.Fprintf(w, "           %s\n", f)
		}
	}
	fmt.Fprintf(w, "Install time: %.1fs\n", rep.Seconds)
	if len(rep.Pending) > 0 {
		fmt.Fprintln(w, "\nStill to do")
		for _, p := range rep.Pending {
			fmt.Fprintf(w, "  - %s\n", p)
		}
	}
	if rep.Doctor != nil {
		printSetupDoctor(w, *rep.Doctor)
	}
	if !rep.OK {
		fmt.Fprintln(w, "Some steps failed: fix the cause, then run `umbra setup --resume`.")
	}
}

// printSetupDoctor prints the doctor's tally and each check that is not a pass.
func printSetupDoctor(w io.Writer, d umbra.DoctorReport) {
	n := map[umbra.CheckStatus]int{}
	for _, c := range d.Checks {
		n[c.Status]++
	}
	fmt.Fprintf(w, "\nDoctor (%s Mode): %d pass, %d warn, %d fail\n", d.Mode, n[umbra.CheckPass], n[umbra.CheckWarn], n[umbra.CheckFail])
	for _, c := range d.Checks {
		if c.Status == umbra.CheckPass {
			continue
		}
		fmt.Fprintf(w, "  %-4s  %-20s  %s\n", strings.ToUpper(string(c.Status)), c.Name, c.Message)
		if c.Hint != "" {
			fmt.Fprintf(w, "        hint: %s\n", c.Hint)
		}
	}
}

// readLine reads the first line of r, without its line ending.
func readLine(r io.Reader) string {
	line, _ := bufio.NewReader(r).ReadString('\n')
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
}

// writeJSONLine writes v as one line of JSON.
func writeJSONLine(w io.Writer, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.Write(append(raw, '\n'))
}
