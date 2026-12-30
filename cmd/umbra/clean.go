package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

func runClean(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	fs.SetOutput(stderr)

	cache := fs.Bool("cache", false, "also clear mise, shell init, and zcompdump caches (then rebuild)")
	dryRun := fs.Bool("dry-run", false, "show what would be cleaned without removing files")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
	if err != nil {
		fmt.Fprintf(stderr, "umbra clean: %v\n", err)
		return 1
	}
	res, err := eng.Clean(umbra.CleanOptions{Cache: *cache, DryRun: *dryRun})
	if err != nil {
		fmt.Fprintf(stderr, "umbra clean: %v\n", err)
		return 1
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, res)
	}
	verb := "Cleaned"
	if res.DryRun {
		verb = "Would clean"
	}
	fmt.Fprintf(stdout, "%s: mise_pruned=%v cache_cleared=%v logs_removed=%d backups_removed=%d bytes=%d\n",
		verb, res.MisePruned, res.CacheCleared, len(res.LogsRemoved), len(res.BackupsRemoved), res.BytesFreed)
	return 0
}
