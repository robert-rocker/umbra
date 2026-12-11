package manifests_test

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

type lockPackage struct {
	name   string
	sdist  bool
	wheels []string
}

// parseUVLock reads the [[package]] blocks of a uv.lock line by line.
func parseUVLock(t *testing.T, path string) []lockPackage {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	wheelFile := regexp.MustCompile(`url = "[^"]*/([^"/]+\.whl)"`)
	var pkgs []lockPackage
	var cur *lockPackage
	inWheels := false
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case line == "[[package]]":
			pkgs = append(pkgs, lockPackage{})
			cur = &pkgs[len(pkgs)-1]
			inWheels = false
		case cur == nil:
		case strings.HasPrefix(line, "name = "):
			cur.name = strings.Trim(strings.TrimPrefix(line, "name = "), `"`)
		case strings.HasPrefix(line, "sdist = "):
			cur.sdist = true
		case strings.HasPrefix(line, "wheels = ["):
			inWheels = true
		case inWheels && line == "]":
			inWheels = false
		case inWheels:
			if m := wheelFile.FindStringSubmatch(line); m != nil {
				cur.wheels = append(cur.wheels, m[1])
			}
		}
	}
	return pkgs
}

// uv picks the system python3 unless ai/.python-version pins one; a distro with
// a newer CPython than the wheels cover (Fedora 45's 3.15) then fails the sync.
func TestAIPythonHasWheelsForEveryWheelOnlyPackage(t *testing.T) {
	raw, err := os.ReadFile("../ai/.python-version")
	if err != nil {
		t.Fatalf("ai/.python-version is required so uv does not use the system python: %v", err)
	}
	version := strings.TrimSpace(string(raw))
	m := regexp.MustCompile(`^3\.(\d+)$`).FindStringSubmatch(version)
	if m == nil {
		t.Fatalf("ai/.python-version = %q, want the form 3.N", version)
	}
	want := "-cp3" + m[1] + "-"

	portable := []string{"-py3-", "-py2.py3-", "-abi3-", "-none-"}
	var offenders []string
	for _, p := range parseUVLock(t, "../ai/uv.lock") {
		if p.sdist || len(p.wheels) == 0 {
			continue
		}
		versionSpecific, hasWant := true, false
		for _, w := range p.wheels {
			for _, tag := range portable {
				if strings.Contains(w, tag) {
					versionSpecific = false
				}
			}
			if strings.Contains(w, want) {
				hasWant = true
			}
		}
		if versionSpecific && !hasWant {
			offenders = append(offenders, p.name)
		}
	}
	if len(offenders) > 0 {
		t.Errorf("python %s: wheel-only packages without a %q wheel: %s", version, strings.Trim(want, "-"), strings.Join(offenders, ", "))
	}
}
