package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

func runTool(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	sub := "list"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}

	switch sub {
	case "list":
		fs := flag.NewFlagSet("tool list", flag.ContinueOnError)
		fs.SetOutput(stderr)
		jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
		manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
		homeDir := fs.String("home-dir", "", "override target home directory")
		stateDir := fs.String("state-dir", "", "override state directory")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
		if err != nil {
			fmt.Fprintf(stderr, "umbra tool list: %v\n", err)
			return 1
		}
		tools, err := eng.ListTools()
		if err != nil {
			fmt.Fprintf(stderr, "umbra tool list: %v\n", err)
			return 1
		}
		if *jsonOut {
			return writeJSON(stdout, stderr, tools)
		}
		for _, t := range tools {
			state := "-"
			switch {
			case t.BlockedReason != "":
				state = "blocked"
			case t.Installed && t.Selected:
				state = "active"
			case t.Selected:
				state = "selected"
			case t.Installed:
				state = "installed"
			}
			fmt.Fprintf(stdout, "%-12s  %-9s  %-10s  %-28s  %s\n", t.ID, state, t.Component, t.MisePkg, t.Description)
		}
		return 0

	case "info":
		fs := flag.NewFlagSet("tool info", flag.ContinueOnError)
		fs.SetOutput(stderr)
		jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
		manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
		homeDir := fs.String("home-dir", "", "override target home directory")
		stateDir := fs.String("state-dir", "", "override state directory")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		rem := fs.Args()
		if len(rem) == 0 {
			fmt.Fprintln(stderr, "umbra tool info: pass a tool id")
			return 2
		}
		id := rem[0]
		if err := fs.Parse(rem[1:]); err != nil {
			return 2
		}
		eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
		if err != nil {
			fmt.Fprintf(stderr, "umbra tool info: %v\n", err)
			return 1
		}
		tools, err := eng.ListTools()
		if err != nil {
			fmt.Fprintf(stderr, "umbra tool info: %v\n", err)
			return 1
		}
		for _, t := range tools {
			if t.ID != id {
				continue
			}
			if *jsonOut {
				return writeJSON(stdout, stderr, t)
			}
			fmt.Fprintf(stdout, "id:          %s\n", t.ID)
			fmt.Fprintf(stdout, "component:   %s\n", t.Component)
			fmt.Fprintf(stdout, "mise_pkg:    %s\n", t.MisePkg)
			if t.Command != "" {
				fmt.Fprintf(stdout, "command:     %s\n", t.Command)
			}
			fmt.Fprintf(stdout, "description: %s\n", t.Description)
			fmt.Fprintf(stdout, "work_safe:   %v\n", t.WorkSafe)
			fmt.Fprintf(stdout, "selected:    %v\n", t.Selected)
			fmt.Fprintf(stdout, "installed:   %v\n", t.Installed)
			if len(t.DependsOn) > 0 {
				fmt.Fprintf(stdout, "depends_on:  %s\n", strings.Join(t.DependsOn, ", "))
			}
			if t.BlockedReason != "" {
				fmt.Fprintf(stdout, "blocked:     %s\n", t.BlockedReason)
			}
			return 0
		}
		fmt.Fprintf(stderr, "umbra tool info: unknown tool %q\n", id)
		return 2

	case "add", "remove":
		fs := flag.NewFlagSet("tool "+sub, flag.ContinueOnError)
		fs.SetOutput(stderr)
		dryRun := fs.Bool("dry-run", false, "preview manifest/mise changes without writing")
		jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
		manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
		homeDir := fs.String("home-dir", "", "override target home directory")
		stateDir := fs.String("state-dir", "", "override state directory")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		var ids []string
		for _, a := range fs.Args() {
			if strings.HasPrefix(a, "-") {
				if err := fs.Parse(fs.Args()[len(ids):]); err != nil {
					return 2
				}
				break
			}
			ids = append(ids, a)
		}
		if len(ids) == 0 {
			fmt.Fprintf(stderr, "umbra tool %s: name at least one tool id\n", sub)
			return 2
		}
		eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
		if err != nil {
			fmt.Fprintf(stderr, "umbra tool %s: %v\n", sub, err)
			return 1
		}
		var addIDs, remIDs []string
		if sub == "add" {
			addIDs = ids
		} else {
			remIDs = ids
		}
		var emit umbra.EventHandler
		if !*jsonOut {
			emit = func(ev umbra.Event) {
				if ev.Status == "start" {
					return
				}
				fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", strings.ToUpper(ev.Status), ev.Phase, ev.ActionID, ev.Message)
			}
		}
		res, err := eng.MutateTools(addIDs, remIDs, *dryRun, emit)
		if err != nil {
			fmt.Fprintf(stderr, "umbra tool %s: %v\n", sub, err)
			return 1
		}
		if *jsonOut {
			return writeJSON(stdout, stderr, res)
		}
		if *dryRun {
			fmt.Fprintf(stdout, "Dry run: would %s %s\n", sub, strings.Join(ids, ", "))
			return 0
		}
		fmt.Fprintf(stdout, "Updated manifest and ran mise (%s: %s)\n", sub, strings.Join(ids, ", "))
		return 0

	default:
		fmt.Fprintf(stderr, "umbra tool: unknown subcommand %q (list, info, add, or remove)\n", sub)
		return 2
	}
}
