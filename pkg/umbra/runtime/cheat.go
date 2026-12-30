package runtime

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/robert-rocker/umbra/internal/cheat"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

func (e *engine) loadCheats() ([]umbra.CheatEntry, error) {
	raw, err := fs.ReadFile(e.fsys, "cheats.json")
	if err != nil {
		// Fall back to empty curated list when a custom manifest dir lacks cheats.json.
		raw = nil
	}
	env := e.detectEnv()
	return cheat.Load(raw, e.bundle.Tools.Tools, env.HomeDir)
}

func (e *engine) Cheats(opts umbra.CheatOptions) ([]umbra.CheatEntry, error) {
	entries, err := e.loadCheats()
	if err != nil {
		return nil, fmt.Errorf("load cheats: %w", err)
	}
	cat := opts.Category
	if cat == "" {
		cat = umbra.CheatAll
	}
	return cheat.Search(entries, opts.Query, cat), nil
}

func (e *engine) CheatLookup(ctx context.Context, query string, online bool) (umbra.CheatEntry, error) {
	entries, err := e.loadCheats()
	if err != nil {
		return umbra.CheatEntry{}, fmt.Errorf("load cheats: %w", err)
	}
	return cheat.Lookup(ctx, entries, query, online, e.runner, e.mdHTTP, "")
}
