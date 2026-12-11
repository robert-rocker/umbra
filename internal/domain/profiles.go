package domain

import (
	"fmt"
	"slices"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// ResolveTools returns the catalog ids to install for a profile and a person's changes to it:
// the profile's tools the Mode allows, plus delta.Add, minus delta.Remove, closed over Requires,
// in catalog order. It refuses an unknown id, an added tool the Mode blocks, and removing a tool
// that another selected tool requires.
func ResolveTools(cat ToolCatalog, mode ModeManifest, profile umbra.Profile, delta umbra.ToolDelta) ([]string, error) {
	byID := make(map[string]ToolSpec, len(cat.Tools))
	for _, t := range cat.Tools {
		byID[t.ID] = t
	}
	for _, id := range slices.Concat(delta.Add, delta.Remove) {
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("unknown tool %q", id)
		}
	}
	blocked := func(t ToolSpec) error {
		if !EvaluateTool(mode, t).Allowed {
			return fmt.Errorf("tool %q is not allowed in %s Mode", t.ID, mode.Name)
		}
		return nil
	}

	selected := map[string]bool{}
	for _, t := range cat.Tools {
		// A profile is a suggestion: what the Mode blocks is left out, not an error.
		if slices.Contains(t.Profiles, string(profile)) && blocked(t) == nil {
			selected[t.ID] = true
		}
	}
	for _, id := range delta.Add {
		if err := blocked(byID[id]); err != nil {
			return nil, err
		}
		selected[id] = true
	}
	for _, id := range delta.Remove {
		delete(selected, id)
	}

	// Close over Requires, in catalog order so the error names the first dependent.
	for changed := true; changed; {
		changed = false
		for _, t := range cat.Tools {
			if !selected[t.ID] {
				continue
			}
			for _, req := range t.Requires {
				if selected[req] {
					continue
				}
				dep, ok := byID[req]
				if !ok {
					return nil, fmt.Errorf("tool %q requires unknown tool %q", t.ID, req)
				}
				if slices.Contains(delta.Remove, req) {
					return nil, fmt.Errorf("%q is required by %q", req, t.ID)
				}
				if err := blocked(dep); err != nil {
					return nil, fmt.Errorf("%w (required by %q)", err, t.ID)
				}
				selected[req] = true
				changed = true
			}
		}
	}

	out := []string{} // never nil: nil means "no explicit list" to the planner
	for _, t := range cat.Tools {
		if selected[t.ID] {
			out = append(out, t.ID)
		}
	}
	return out, nil
}
