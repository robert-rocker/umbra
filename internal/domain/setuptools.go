package domain

import (
	"fmt"
	"slices"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// SetupDelta is the tool delta a manifest asks for: its tools, its ai.tools over the profile's
// ai tools, and uv for the Orchestrator or any selected AI tool (which wins over a removal of uv).
func SetupDelta(cat []ToolSpec, m umbra.SetupManifest) (umbra.ToolDelta, error) {
	for _, id := range m.AI.Tools {
		i := slices.IndexFunc(cat, func(t ToolSpec) bool { return t.ID == id })
		if i < 0 || cat[i].Category != "ai" {
			return umbra.ToolDelta{}, fmt.Errorf("ai.tools %q: not an ai tool in the catalog", id)
		}
	}
	d := AIDelta(cat, m.Profile, m.Tools, m.AI.Tools)
	needUV := m.Agents.Orchestrator
	if !needUV {
		for _, t := range cat {
			if t.Category != "ai" {
				continue
			}
			selected := slices.Contains(t.Profiles, string(m.Profile))
			if slices.Contains(d.Add, t.ID) {
				selected = true
			}
			if slices.Contains(d.Remove, t.ID) {
				selected = false
			}
			if selected {
				needUV = true
				break
			}
		}
	}
	if needUV {
		d.Remove = slices.DeleteFunc(slices.Clone(d.Remove), func(id string) bool { return id == "uv" })
		inProfile := slices.ContainsFunc(cat, func(t ToolSpec) bool {
			return t.ID == "uv" && slices.Contains(t.Profiles, string(m.Profile))
		})
		if !inProfile && !slices.Contains(d.Add, "uv") {
			d.Add = append(slices.Clone(d.Add), "uv")
		}
	}
	return d, nil
}

// AIDelta turns the manifest's ai.tools into adds and removes over the profile's ai-category
// tools: what is listed and not in the profile is added, what the profile has and is not listed
// is removed. A nil ai changes nothing.
func AIDelta(cat []ToolSpec, p umbra.Profile, d umbra.ToolDelta, ai []string) umbra.ToolDelta {
	if ai == nil {
		return d
	}
	out := umbra.ToolDelta{Add: slices.Clone(d.Add), Remove: slices.Clone(d.Remove)}
	inProfile := map[string]bool{}
	for _, t := range cat {
		if t.Category == "ai" && slices.Contains(t.Profiles, string(p)) {
			inProfile[t.ID] = true
			if !slices.Contains(ai, t.ID) && !slices.Contains(out.Remove, t.ID) {
				out.Remove = append(out.Remove, t.ID)
			}
		}
	}
	for _, id := range ai {
		if !inProfile[id] && !slices.Contains(out.Add, id) {
			out.Add = append(out.Add, id)
		}
	}
	return out
}

// SetupTools is the catalog ids a setup manifest installs under a Mode: the same resolution
// Setup runs (SetupDelta, then ResolveTools).
func SetupTools(cat ToolCatalog, mode ModeManifest, m umbra.SetupManifest) ([]string, error) {
	d, err := SetupDelta(cat.Tools, m)
	if err != nil {
		return nil, err
	}
	return ResolveTools(cat, mode, m.Profile, d)
}
