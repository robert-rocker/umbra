package wizard

import (
	"slices"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// toolTree holds the interactive state of the categorized Tools tree screen.
// Parent selection state ([■] / [-] / [ ]) is always derived from children in rows(),
// never stored separately.
type toolTree struct {
	open      map[string]bool
	filter    string
	filtering bool
	cursor    int
	animCat   string // category currently animating fold/unfold (<= 4 frames)
	animRows  int    // how many child rows are visible during fold/unfold animation
	animDir   int    // +1 unfolding, -1 folding
}

// treeRow is one rendered row of the tool tree (either a category header or a tool leaf).
type treeRow struct {
	IsCategory    bool
	Category      string
	Tool          umbra.CatalogTool
	SelectedCount int
	TotalCount    int
	Open          bool
	Last          bool
	Checked       bool
	InDefault     bool
	Locked        bool
	LockReason    string
}

func newToolTree(cat umbra.SetupCatalog) toolTree {
	open := map[string]bool{}
	for _, t := range cat.Tools {
		if t.Category != "ai" && t.Category != "" {
			open[t.Category] = true
		}
	}
	return toolTree{open: open}
}

// rows computes the deterministic list of visible category and tool rows for the Tools screen.
// Parent counts and tri-state markers are derived directly from ticks and catalog children.
func (t *toolTree) rows(cat umbra.SetupCatalog, ticks map[string]bool, profile umbra.Profile, mode umbra.Mode) []treeRow {
	if t.open == nil {
		t.open = map[string]bool{}
	}
	var cats []string
	byCat := map[string][]umbra.CatalogTool{}
	for _, tool := range cat.Tools {
		if tool.Category == "ai" {
			continue
		}
		c := tool.Category
		if c == "" {
			c = "other"
		}
		if _, ok := byCat[c]; !ok {
			cats = append(cats, c)
		}
		byCat[c] = append(byCat[c], tool)
	}

	needle := strings.ToLower(strings.TrimSpace(t.filter))
	var out []treeRow
	for _, c := range cats {
		all := byCat[c]
		var matched []umbra.CatalogTool
		selCount := 0
		for _, tool := range all {
			locked := mode == umbra.ModeWork && !tool.WorkSafe
			on := !locked && ticks[tool.ID]
			if on {
				selCount++
			}
			if needle == "" ||
				strings.Contains(strings.ToLower(tool.ID), needle) ||
				strings.Contains(strings.ToLower(tool.Description), needle) ||
				strings.Contains(strings.ToLower(c), needle) {
				matched = append(matched, tool)
			}
		}
		if len(matched) == 0 {
			continue
		}
		isOpen := needle != "" || t.open[c]
		if t.animCat == c && t.animDir < 0 && t.animRows > 0 {
			isOpen = true
		}
		out = append(out, treeRow{
			IsCategory:    true,
			Category:      c,
			SelectedCount: selCount,
			TotalCount:    len(all),
			Open:          isOpen,
		})
		if !isOpen {
			continue
		}
		limit := len(matched)
		if t.animCat == c && t.animRows > 0 && t.animRows < limit {
			limit = t.animRows
		}
		for i := 0; i < limit; i++ {
			tool := matched[i]
			locked := mode == umbra.ModeWork && !tool.WorkSafe
			lockReason := ""
			if locked {
				lockReason = "work mode"
			}
			out = append(out, treeRow{
				Category:   c,
				Tool:       tool,
				Last:       i == limit-1,
				Checked:    !locked && ticks[tool.ID],
				InDefault:  slices.Contains(tool.Profiles, profile),
				Locked:     locked,
				LockReason: lockReason,
			})
		}
	}
	return out
}

// summary returns (selected, total, added, removed) against profile for non-AI tools.
func toolSummary(cat umbra.SetupCatalog, ticks map[string]bool, profile umbra.Profile, mode umbra.Mode) (sel, total, added, removed int) {
	for _, tool := range cat.Tools {
		if tool.Category == "ai" {
			continue
		}
		total++
		locked := mode == umbra.ModeWork && !tool.WorkSafe
		on := !locked && ticks[tool.ID]
		inDef := !locked && slices.Contains(tool.Profiles, profile)
		if on {
			sel++
		}
		if on && !inDef {
			added++
		} else if !on && inDef {
			removed++
		}
	}
	return
}

// categoryMarker returns the tri-state glyph ([■], [-], [ ]) derived strictly from children.
func (r treeRow) categoryMarker() string {
	switch {
	case r.TotalCount > 0 && r.SelectedCount == r.TotalCount:
		return "[■]"
	case r.SelectedCount == 0:
		return "[ ]"
	default:
		return "[-]"
	}
}
