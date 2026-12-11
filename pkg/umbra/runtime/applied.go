package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// applied is what the last setup run put on the machine, so a re-run can undo what the person
// has unticked since (D23). It lives in <state>/setup/applied.json, in the state dir of whoever
// ran the tools and config stages.
type applied struct {
	// Tools are the catalog ids of the mise tools Umbra installed.
	Tools []string `json:"tools,omitempty"`
	// Configs are the ledger ids of the configs Umbra deployed.
	Configs []string `json:"configs,omitempty"`
	// Shell is the login shell the manifest chose.
	Shell umbra.ShellName `json:"shell,omitempty"`
	// AITools are the package-manager AI CLIs; the ai stage fills them in.
	AITools []string `json:"ai_tools,omitempty"`
}

func appliedPath(stateDir string) string { return filepath.Join(stateDir, "setup", "applied.json") }

// readApplied returns the record. A missing file is a first run (no error); an unreadable or
// corrupt one is an error, which the caller treats as a first run: nothing is deleted on a guess.
func readApplied(stateDir string) (applied, error) {
	raw, err := os.ReadFile(appliedPath(stateDir))
	if errors.Is(err, os.ErrNotExist) {
		return applied{}, nil
	}
	if err != nil {
		return applied{}, fmt.Errorf("read %s: %w", appliedPath(stateDir), err)
	}
	var a applied
	if err := json.Unmarshal(raw, &a); err != nil {
		return applied{}, fmt.Errorf("parse %s: %w", appliedPath(stateDir), err)
	}
	return a, nil
}

func writeApplied(stateDir string, a applied) error {
	path := appliedPath(stateDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create setup dir: %w", err)
	}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write applied record: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit applied record: %w", err)
	}
	return nil
}

// plannedToolIDs are the catalog ids of the tools the plan keeps (installed or already there).
func plannedToolIDs(plan umbra.Plan) []string {
	var ids []string
	for _, a := range plan.Actions {
		if a.Kind == umbra.ActionInstallTool && a.ID != "tool:mise:bootstrap" {
			ids = append(ids, toolID(a.ID))
		}
	}
	return ids
}

// plannedConfigIDs are the ledger ids of the configs the plan deploys.
func plannedConfigIDs(plan umbra.Plan) []string {
	var ids []string
	for _, a := range plan.Actions {
		if a.NoOp {
			continue
		}
		if a.Kind == umbra.ActionLinkConfig || (a.Kind == umbra.ActionConfigureOS && a.ID == "os:omarchy-lua-layer") {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// minus is a without the ids in b.
func minus(a, b []string) []string {
	var out []string
	for _, id := range a {
		if !slices.Contains(b, id) {
			out = append(out, id)
		}
	}
	return out
}

// misePkgOf is the mise tool name of a catalog id; false when the catalog does not have it.
func misePkgOf(cat []domain.ToolSpec, id string) (string, bool) {
	i := slices.IndexFunc(cat, func(t domain.ToolSpec) bool { return t.ID == id })
	if i < 0 || cat[i].MisePkg == "" {
		return "", false
	}
	return cat[i].MisePkg, true
}

// unticked are the recorded tools the plan no longer has and the catalog installs with mise.
func unticked(cat []domain.ToolSpec, prev []string, plan umbra.Plan) []string {
	var out []string
	for _, id := range minus(prev, plannedToolIDs(plan)) {
		if _, ok := misePkgOf(cat, id); ok {
			out = append(out, id)
		}
	}
	return out
}

// untickedConfigs are the recorded configs the plan no longer deploys.
func untickedConfigs(prev []string, plan umbra.Plan) []string {
	return minus(prev, plannedConfigIDs(plan))
}

// pruneOne restores one config: Prune with every other ledger id kept, so an edited file fails
// only its own item.
func pruneOne(stateDir, id string, dryRun bool) (deploy.PruneResult, error) {
	st, err := deploy.LoadState(stateDir)
	if err != nil {
		return deploy.PruneResult{}, err
	}
	keep := map[string]bool{}
	for k := range st.Entries {
		keep[k] = k != id
	}
	return deploy.Prune(stateDir, keep, dryRun)
}
