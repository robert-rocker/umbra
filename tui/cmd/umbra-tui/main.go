// Command umbra-tui is the localized Bubble Tea v2 interactive frontend for
// Umbra (ADR 0050). It lives in its own Go module (tui/go.mod) so Bubble Tea
// and Lip Gloss dependencies never enter the zero-dependency root umbra binary.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
	"github.com/robert-rocker/umbra/tui/internal/palette"
	"github.com/robert-rocker/umbra/tui/internal/spotlight"
	"github.com/robert-rocker/umbra/tui/internal/wizard"
)

var version = "2.0.0-dev"

func main() {
	os.Exit(run())
}

// programOptions are the options of every program, `setup` or not: any of them can reach the
// Running screen, where the run must end through Setup (it revokes its sudoers grant). So the
// program never handles SIGINT and SIGTERM itself; wizard.ForwardSignals turns them into messages.
func programOptions(tty *os.File) []tea.ProgramOption {
	opts := []tea.ProgramOption{tea.WithoutSignalHandler()}
	if tty != nil {
		opts = append(opts, tea.WithInput(tty))
	}
	return opts
}

// umbraName is a program's file name on this OS.
func umbraName(name string) string {
	if goruntime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// engineOptions completes the flags' options as `umbra setup` does: SelfPath is the umbra next
// to the running umbra-tui (symlinks resolved), else the one on PATH, and AIDir is found from
// it. The user stage copies that umbra to the new user, and the ai and agents stages need the
// AI directory; without an umbra the run cannot work, so that is an error.
func engineOptions(opts runtime.Options, exe func() (string, error), look func(string) (string, error), getenv func(string) string) (runtime.Options, error) {
	name := umbraName("umbra")
	where := "the directory of umbra-tui"
	if self, err := exe(); err == nil {
		if real, err := filepath.EvalSymlinks(self); err == nil {
			self = real
		}
		dir := filepath.Dir(self)
		where = dir
		next := filepath.Join(dir, name)
		if fi, err := os.Stat(next); err == nil && fi.Mode().IsRegular() && (goruntime.GOOS == "windows" || fi.Mode()&0o111 != 0) {
			opts.SelfPath = next
		}
	}
	if opts.SelfPath == "" {
		p, err := look(name)
		if err != nil || p == "" {
			return opts, fmt.Errorf("no %s in %s or on PATH: setup copies umbra to the new user and runs its AI tools; "+
				"install umbra next to umbra-tui (install.sh does)", name, where)
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		opts.SelfPath = p
	}
	opts.AIDir = runtime.FindAIDir(getenv, opts.SelfPath)
	return opts, nil
}

func run() int {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "spotlight" {
		return runSpotlight(args[1:])
	}
	setup := len(args) > 0 && args[0] == "setup"
	if setup {
		args = args[1:]
	}
	showVersion := flag.Bool("version", false, "print version and exit")
	dryRun := flag.Bool("dry-run", false, "start wizard in dry-run mode")
	skipPackages := flag.Bool("skip-packages", false, "skip native OS package installs")
	skipTools := flag.Bool("skip-tools", false, "skip mise universal CLI/dev tool installs")
	manifestDir := flag.String("manifest-dir", "", "override embedded manifests")
	sourceDir := flag.String("source-dir", "", "local repo directory for config/ assets")
	homeDir := flag.String("home-dir", "", "override target home directory")
	stateDir := flag.String("state-dir", "", "override state ledger directory")
	resume := flag.Bool("resume", false, "setup: skip the stages the last run finished (on Windows: continue after the restart)")
	modeFlag := flag.String("mode", "", "setup: personal or work, for an environment with no Mode yet")
	themeFlag := flag.String("theme", "", "setup: the theme the Theme screen opens on (umbra, void or lux)")
	promptFlag := flag.String("prompt", "", "setup: the prompt style the Prompt screen opens on (eclipse, zen, capsule or orbit)")
	fromWindows := flag.Bool("from-windows", false, "setup: mark this Linux run as resumed from the Windows setup handoff")
	distroName := flag.String("distro-name", "", "setup: WSL distro name carried from Windows setup")
	until := flag.String("until", "", "setup: the last stage to run")
	winManifest := flag.String("windows-manifest", "", "setup on Windows: the absolute path of umbra.exe's --manifest, saved for the handoff after a restart (umbra.exe passes it)")
	flag.CommandLine.Parse(args) //nolint:errcheck // ExitOnError

	if *showVersion {
		fmt.Printf("umbra-tui %s\n", version)
		return 0
	}

	opts, err := engineOptions(runtime.Options{
		ManifestDir: *manifestDir,
		SourceDir:   *sourceDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	}, os.Executable, exec.LookPath, os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", err)
		return 1
	}
	eng, err := runtime.NewEngine(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", err)
		return 1
	}

	var mode umbra.Mode
	if *modeFlag != "" {
		var err error
		if mode, err = umbra.ParseMode(*modeFlag); err != nil {
			fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", err)
			return 2
		}
	}
	var theme umbra.ThemeVariant
	if *themeFlag != "" {
		var err error
		if theme, err = umbra.ParseThemeVariant(*themeFlag); err != nil {
			fmt.Fprintf(os.Stderr, "umbra-tui: --theme: %v\n", err)
			return 2
		}
	}
	var promptStyle umbra.PromptStyle
	rawPrompt := *promptFlag
	if rawPrompt == "" {
		rawPrompt = os.Getenv("UMBRA_PROMPT")
	}
	if rawPrompt != "" {
		var err error
		if promptStyle, err = umbra.ParsePromptStyle(rawPrompt); err != nil {
			fmt.Fprintf(os.Stderr, "umbra-tui: --prompt: %v\n", err)
			return 2
		}
	}
	resumedFromWin := *fromWindows || os.Getenv("UMBRA_FROM_WINDOWS") == "1"
	resolvedDistro := *distroName
	if resolvedDistro == "" {
		resolvedDistro = os.Getenv("UMBRA_DISTRO_NAME")
	}
	m := wizard.New(wizard.Config{
		Engine:          eng,
		Lang:            i18n.Detect(os.Getenv),
		DryRun:          *dryRun,
		SkipPackages:    *skipPackages,
		SkipTools:       *skipTools,
		Resume:          *resume,
		Until:           umbra.StageName(*until),
		Mode:            mode,
		Theme:           theme,
		Prompt:          promptStyle,
		FromWindows:     resumedFromWin,
		DistroName:      resolvedDistro,
		ColorProfile:    palette.DetectProfile(os.Getenv),
		Version:         version,
		WindowsManifest: *winManifest,
	})

	// With stdin piped, the wizard reads the person's keys from the terminal.
	tty, err := terminalInput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: no terminal to read from: %v\n", err)
		return 1
	}
	if tty != nil {
		defer tty.Close()
	}
	p := tea.NewProgram(m, programOptions(tty)...)
	defer wizard.ForwardSignals(func(m wizard.Interrupted) { p.Send(m) })()
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", err)
		return 1
	}
	res := finalModel.(wizard.Model)
	if !res.Aborted() && res.Err() != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", res.Err())
	}
	if res.ExitCode() == 0 && res.WantsCurtain() {
		res.WriteCurtain(os.Stdout)
	}
	// 130 quit, 1 failed, 10 (Windows) restart pending, 0 done: umbra.exe then hands off.
	return res.ExitCode()
}

func runSpotlight(args []string) int {
	fl := flag.NewFlagSet("spotlight", flag.ContinueOnError)
	query := fl.String("query", "", "initial search query")
	category := fl.String("category", "", "filter category (all, umbra, tools, keys, tldr, custom)")
	outFile := fl.String("out-file", "", "write selected command to this file instead of stdout")
	themeFlag := fl.String("theme", "", "theme variant (umbra, void, or lux)")
	online := fl.Bool("online", false, "immediately run opt-in cheat.sh lookup for --query")
	manifestDir := fl.String("manifest-dir", "", "override embedded manifests")
	sourceDir := fl.String("source-dir", "", "local repo directory for config/ assets")
	homeDir := fl.String("home-dir", "", "override target home directory")
	stateDir := fl.String("state-dir", "", "override state ledger directory")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	cat, err := umbra.ParseCheatCategory(*category)
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui spotlight: %v\n", err)
		return 2
	}
	var theme umbra.ThemeVariant
	if *themeFlag != "" {
		theme, err = umbra.ParseThemeVariant(*themeFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "umbra-tui spotlight: --theme: %v\n", err)
			return 2
		}
	}
	eng, err := runtime.NewEngine(runtime.Options{
		ManifestDir: *manifestDir,
		SourceDir:   *sourceDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui spotlight: %v\n", err)
		return 1
	}
	if theme == "" {
		if m, ok, merr := eng.LoadSetupManifest(); merr == nil && ok && m.Theme != "" {
			theme = m.Theme
		} else {
			theme = umbra.ThemeUmbra
		}
	}
	m := spotlight.New(spotlight.Config{
		Engine:       eng,
		Query:        *query,
		Category:     cat,
		Theme:        theme,
		ColorProfile: palette.DetectProfile(os.Getenv),
		Online:       *online,
	})
	tty, err := terminalInput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui spotlight: no terminal to read from: %v\n", err)
		return 1
	}
	if tty != nil {
		defer tty.Close()
	}
	pOpts := programOptions(tty)
	if *outFile != "" {
		pOpts = append(pOpts, tea.WithOutput(os.Stderr))
	}
	p := tea.NewProgram(m, pOpts...)
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui spotlight: %v\n", err)
		return 1
	}
	res := finalModel.(spotlight.Model)
	if res.Err() != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui spotlight: %v\n", res.Err())
		return 1
	}
	if res.ExitCode() == 0 && res.Picked() != "" {
		if *outFile != "" {
			if err := os.WriteFile(*outFile, []byte(res.Picked()+"\n"), 0o600); err != nil {
				fmt.Fprintf(os.Stderr, "umbra-tui spotlight: %v\n", err)
				return 1
			}
		} else {
			fmt.Fprintln(os.Stdout, res.Picked())
		}
	}
	return res.ExitCode()
}

