package winsys

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestScriptPolicy(t *testing.T) {
	list := func(machine, user, current, local string) string {
		// Process holds what a parent started pwsh with: it says nothing about a new window.
		return "MachinePolicy=" + machine + "\r\nUserPolicy=" + user + "\r\nProcess=Bypass\r\nCurrentUser=" + current + "\r\nLocalMachine=" + local + "\r\n"
	}
	const plain, flag = "pwsh.exe -NoLogo", "pwsh.exe -NoLogo -ExecutionPolicy RemoteSigned"
	for name, c := range map[string]struct {
		out         string
		blocks, gpo bool
		cmd         string
	}{
		"nothing set":        {list("Undefined", "Undefined", "Undefined", "Undefined"), true, false, flag},
		"restricted":         {list("Undefined", "Undefined", "Undefined", "Restricted"), true, false, flag},
		"user allows":        {list("Undefined", "Undefined", "RemoteSigned", "Restricted"), false, false, plain},
		"signed by choice":   {list("Undefined", "Undefined", "AllSigned", "RemoteSigned"), true, false, plain},
		"gpo signed only":    {list("AllSigned", "Undefined", "Bypass", "Bypass"), true, true, plain},
		"gpo user no script": {list("Undefined", "Restricted", "Bypass", "Bypass"), true, true, plain},
		"gpo allows":         {list("RemoteSigned", "Restricted", "Undefined", "Undefined"), false, true, plain},
	} {
		r := &fakeRunner{fn: func(call) (string, error) { return c.out, nil }}
		p, err := ReadScriptPolicy(context.Background(), r)
		if err != nil || p.Blocks() != c.blocks || p.ByGroupPolicy() != c.gpo || PowerShellCommandline(p) != c.cmd {
			t.Errorf("%s: %+v (blocks %v, gpo %v, %q), %v", name, p, p.Blocks(), p.ByGroupPolicy(), PowerShellCommandline(p), err)
		}
		if !slices.Contains(r.calls[0].args, "-NoProfile") {
			t.Errorf("%s: the policy is read with the profile: %v", name, r.calls[0].args)
		}
	}
	if _, err := ReadScriptPolicy(context.Background(), &fakeRunner{}); err == nil {
		t.Error("an empty answer is a policy")
	}
	b, err := PowerShellFragment(umbra.ThemeUmbra, "Face", ScriptPolicy{Policy: "Restricted"})
	if err != nil || !strings.Contains(string(b), `"`+flag+`"`) {
		t.Errorf("fragment = %s, %v", b, err)
	}
}

// Umbra sets up PowerShell 7 only, and starts a PowerShell of its own without the profile, so a
// broken or blocked one never prints into setup.
func TestPowerShellStartsWithoutTheProfile(t *testing.T) {
	root := filepath.Join("..", "..")
	// Arguments built elsewhere (@bootArgs, args...) have their own tests. The benchmark and the terminal profile are there to load it.
	loads := regexp.MustCompile(`-NoLogo -Command exit|@\('-NoLogo', '-Command', 'exit'\)`)
	starts := regexp.MustCompile(`(?:&\s+(?:pwsh|powershell)(?:\.exe)?\b|&\s+\$pwshCmd\.Source\b|Run\(ctx, "(?:pwsh|powershell\.exe)")(.*)`)
	seen := 0
	check := func(path string) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, `Documents\WindowsPowerShell`) || strings.Contains(line, `WindowsPowerShell\profile`) {
				t.Errorf("%s:%d touches the Windows PowerShell 5.1 profile: %s", path, i+1, line)
			}
			if !starts.MatchString(line) || loads.MatchString(line) || strings.Contains(line, "@bootArgs") || strings.Contains(line, "@ArgList") || strings.Contains(line, "args...") {
				continue
			}
			seen++
			if !strings.Contains(line, "-NoProfile") {
				t.Errorf("%s:%d starts PowerShell with the profile: %s", path, i+1, strings.TrimSpace(line))
			}
		}
	}
	check(filepath.Join(root, "install.ps1"))
	for _, dir := range []string{"config", "internal", "pkg", "cmd", filepath.Join("tui", "internal")} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !strings.HasSuffix(p, "_test.go") && (strings.HasSuffix(p, ".go") || strings.HasSuffix(p, ".ps1")) {
				check(p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 4 {
		t.Errorf("only %d starts found: the pattern no longer matches", seen)
	}
}
