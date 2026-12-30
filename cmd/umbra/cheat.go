package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

func runCheat(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("cheat", flag.ContinueOnError)
	fs.SetOutput(stderr)

	online := fs.Bool("online", false, "opt in to live cheat.sh lookup for the query")
	insert := fs.Bool("insert", false, "print only the selected command (used by Alt+/ and Ctrl+/ shell hotkeys)")
	categoryFlag := fs.String("category", "", "filter category: all, umbra, tools, keys, tldr, or custom")
	themeFlag := fs.String("theme", "", "theme variant for Spotlight modal (umbra, void, or lux)")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	cat, err := umbra.ParseCheatCategory(*categoryFlag)
	if err != nil {
		fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
		return 2
	}
	var theme umbra.ThemeVariant
	if *themeFlag != "" {
		theme, err = umbra.ParseThemeVariant(*themeFlag)
		if err != nil {
			fmt.Fprintf(stderr, "umbra cheat: --theme: %v\n", err)
			return 2
		}
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))

	opts := runtime.Options{
		ManifestDir: *manifestDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	}
	eng, err := newEng(opts)
	if err != nil {
		fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
		return 1
	}

	// JSON mode: direct CLI query without launching the modal.
	if *jsonOut {
		if *online && query != "" {
			entry, err := eng.CheatLookup(context.Background(), query, true)
			if err != nil {
				fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
				return 1
			}
			return writeJSON(stdout, stderr, entry)
		}
		entries, err := eng.Cheats(umbra.CheatOptions{Query: query, Category: cat})
		if err != nil {
			fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
			return 1
		}
		return writeJSON(stdout, stderr, entries)
	}

	// Explicit online lookup on CLI (non-TTY or direct lookup without --insert).
	if *online && query != "" && (!ttyAvailable() || !*insert) {
		entry, err := eng.CheatLookup(context.Background(), query, true)
		if err != nil {
			fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
			return 1
		}
		if *insert {
			if cmd := cheatPick(entry); cmd != "" {
				fmt.Fprintln(stdout, cmd)
			}
			return 0
		}
		printCheatEntry(stdout, entry)
		return 0
	}

	// Interactive TTY: open centered Spotlight modal via umbra-tui.
	if tuiPath, ok := openTUI(exec.LookPath, ttyAvailable); ok {
		tuiArgs := []string{"spotlight"}
		if query != "" {
			tuiArgs = append(tuiArgs, "--query", query)
		}
		if cat != "" && cat != umbra.CheatAll {
			tuiArgs = append(tuiArgs, "--category", string(cat))
		}
		if theme != "" {
			tuiArgs = append(tuiArgs, "--theme", string(theme))
		}
		if *online {
			tuiArgs = append(tuiArgs, "--online")
		}
		if *manifestDir != "" {
			tuiArgs = append(tuiArgs, "--manifest-dir", *manifestDir)
		}
		if *homeDir != "" {
			tuiArgs = append(tuiArgs, "--home-dir", *homeDir)
		}
		if *stateDir != "" {
			tuiArgs = append(tuiArgs, "--state-dir", *stateDir)
		}
		var outFile string
		if *insert {
			f, ferr := os.CreateTemp("", "umbra-cheat-*.txt")
			if ferr == nil {
				outFile = f.Name()
				_ = f.Close()
				defer os.Remove(outFile)
				tuiArgs = append(tuiArgs, "--out-file", outFile)
			}
		}
		cmd := exec.Command(tuiPath, tuiArgs...)
		cmd.Stdin = os.Stdin
		if *insert {
			// Render the TUI on stderr so stdout receives only the picked command.
			cmd.Stdout = stderr
		} else {
			cmd.Stdout = stdout
		}
		cmd.Stderr = stderr
		err := cmd.Run()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode()
			}
			fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
			return 1
		}
		if outFile != "" {
			if raw, rerr := os.ReadFile(outFile); rerr == nil {
				if picked := strings.TrimSpace(string(raw)); picked != "" {
					fmt.Fprintln(stdout, picked)
				}
			}
		}
		return 0
	}

	// Non-TTY or missing umbra-tui fallback: offline CLI search.
	entries, err := eng.Cheats(umbra.CheatOptions{Query: query, Category: cat})
	if err != nil {
		fmt.Fprintf(stderr, "umbra cheat: %v\n", err)
		return 1
	}
	if len(entries) == 0 {
		if query != "" {
			fmt.Fprintf(stderr, "umbra cheat: no offline entry for %q (pass --online for cheat.sh)\n", query)
			return 1
		}
		return 0
	}
	if *insert {
		if cmd := cheatPick(entries[0]); cmd != "" {
			fmt.Fprintln(stdout, cmd)
		}
		return 0
	}
	if query != "" {
		printCheatEntry(stdout, entries[0])
		return 0
	}
	for _, e := range entries {
		fmt.Fprintf(stdout, "%-24s  %-6s  %s\n", e.Title, e.Category, e.Summary)
	}
	return 0
}

func cheatPick(e umbra.CheatEntry) string {
	if strings.TrimSpace(e.Command) != "" {
		return e.Command
	}
	return e.Title
}

func printCheatEntry(w io.Writer, e umbra.CheatEntry) {
	fmt.Fprintf(w, "%s [%s]", e.Title, e.Category)
	if e.Source != "" {
		fmt.Fprintf(w, " (%s)", e.Source)
	}
	fmt.Fprintln(w)
	if e.Summary != "" {
		fmt.Fprintf(w, "  %s\n", e.Summary)
	}
	if e.Command != "" {
		fmt.Fprintf(w, "\n  $ %s\n", e.Command)
	}
	if e.Body != "" {
		fmt.Fprintln(w)
		for _, ln := range strings.Split(e.Body, "\n") {
			fmt.Fprintf(w, "  %s\n", ln)
		}
	}
}
