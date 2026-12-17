package wizard

import (
	"fmt"
	"strings"
)

// ruleResult is the live check status of one distro-naming constraint.
type ruleResult struct {
	OK     bool
	Label  string
	Detail string
}

// validateDistroName checks a proposed WSL distro name against WSL's rules and the host's
// currently installed distros. It is pure so Update and View can call it on every keystroke.
func validateDistroName(name string, existing []string) []ruleResult {
	trimmed := strings.TrimSpace(name)

	charsOK := len(trimmed) > 0 && len(trimmed) <= 64
	if charsOK {
		for _, r := range trimmed {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_') {
				charsOK = false
				break
			}
		}
	}

	startsOK := false
	if len(trimmed) > 0 {
		r := rune(trimmed[0])
		startsOK = (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}

	uniqueOK := len(trimmed) > 0
	for _, ex := range existing {
		if strings.EqualFold(strings.TrimSpace(ex), trimmed) {
			uniqueOK = false
			break
		}
	}

	return []ruleResult{
		{OK: charsOK, Label: "letters, digits, . - _ only"},
		{OK: startsOK, Label: "starts with a letter or digit"},
		{OK: uniqueOK, Label: "not an existing distro"},
	}
}

func distroNameValid(rules []ruleResult) bool {
	for _, r := range rules {
		if !r.OK {
			return false
		}
	}
	return len(rules) > 0
}

func distroNameTaken(name string, existing []string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	for _, ex := range existing {
		if strings.EqualFold(strings.TrimSpace(ex), trimmed) {
			return true
		}
	}
	return false
}

// suggestDistroName picks the first unused "umbra-<family>" (or numbered variant) name.
func suggestDistroName(family string, existing []string) string {
	base := "umbra-" + strings.ToLower(strings.TrimSpace(family))
	if base == "umbra-" {
		base = "umbra-linux"
	}
	if !distroNameTaken(base, existing) {
		return base
	}
	for i := 2; i <= 99; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !distroNameTaken(cand, existing) {
			return cand
		}
	}
	return base + "-new"
}
