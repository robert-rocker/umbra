package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// commonFlags binds the standard directory and JSON flags shared across umbra subcommands.
type commonFlags struct {
	manifestDir *string
	sourceDir   *string
	homeDir     *string
	stateDir    *string
	jsonOut     *bool
}

func bindCommonFlags(fs *flag.FlagSet, withSource, withJSON bool) commonFlags {
	c := commonFlags{
		manifestDir: fs.String("manifest-dir", "", "override embedded manifests"),
		homeDir:     fs.String("home-dir", "", "override target home directory"),
		stateDir:    fs.String("state-dir", "", "override state ledger directory"),
	}
	if withSource {
		c.sourceDir = fs.String("source-dir", "", "local repo directory for config/ assets")
	}
	if withJSON {
		c.jsonOut = fs.Bool("json", false, "emit machine-readable JSON")
	}
	return c
}

func (c commonFlags) options() runtime.Options {
	opts := runtime.Options{
		ManifestDir: *c.manifestDir,
		HomeDir:     *c.homeDir,
		StateDir:    *c.stateDir,
	}
	if c.sourceDir != nil {
		opts.SourceDir = *c.sourceDir
	}
	return opts
}

func (c commonFlags) json() bool {
	return c.jsonOut != nil && *c.jsonOut
}

func (c commonFlags) openEngine(newEng engineFactory, stderr io.Writer, cmdName string) (umbra.Engine, bool) {
	eng, err := newEng(c.options())
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", cmdName, err)
		return nil, false
	}
	return eng, true
}

// selectionFlags binds the selection flags shared by plan, diff, and apply.
type selectionFlags struct {
	mode       *string
	theme      *string
	components *string
	skip       *string
	skipTools  *bool
}

func bindSelectionFlags(fs *flag.FlagSet, modeUsage string) selectionFlags {
	return selectionFlags{
		mode:       fs.String("mode", "", modeUsage),
		theme:      fs.String("theme", string(umbra.ThemeUmbra), "theme variant: umbra, void, or lux"),
		components: fs.String("components", "", "comma-separated component list"),
		skip:       fs.String("skip", "", "comma-separated components to skip"),
		skipTools:  fs.Bool("skip-tools", false, "skip mise universal CLI/dev tool installs"),
	}
}

func (s selectionFlags) parse() (umbra.Selection, error) {
	return parseSelection(*s.mode, *s.theme, *s.components, *s.skip, *s.skipTools)
}

func cliEventPrinter(stdout io.Writer, jsonOut bool) umbra.EventHandler {
	if jsonOut {
		return nil
	}
	return func(ev umbra.Event) {
		if ev.Status == "start" {
			return
		}
		fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", strings.ToUpper(ev.Status), ev.Phase, ev.ActionID, ev.Message)
	}
}
