package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// grantRunner answers `sudo -n rm -f -- <path>`: it removes the file, or fails as sudo does
// without the grant.
type grantRunner struct {
	flakyRunner
	rmFails bool
}

func (g *grantRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "sudo" && len(args) > 1 && args[1] == "rm" {
		g.calls = append(g.calls, name+" "+strings.Join(args, " "))
		if g.rmFails {
			return "", errors.New("sudo: a password is required")
		}
		return "", os.Remove(args[len(args)-1])
	}
	return g.flakyRunner.Run(ctx, name, args...)
}

// grantEngine is robert's engine (not root, Ubuntu) with the grant a killed root run left.
func grantEngine(t *testing.T, r *grantRunner) (umbra.Engine, string) {
	t.Helper()
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state"))
	grant := filepath.Join(tmp, "fsroot", "etc", "sudoers.d", "umbra-setup-robert")
	if err := os.MkdirAll(filepath.Dir(grant), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(grant, []byte("robert ALL=(ALL) NOPASSWD: ALL\n"), 0o440); err != nil {
		t.Fatal(err)
	}
	return eng, grant
}

func TestAPersonsSetupRemovesTheGrantAKilledRootRunLeft(t *testing.T) {
	r := &grantRunner{}
	eng, grant := grantEngine(t, r)
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(grant); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the grant is still there: %v", err)
	}
	if i := slices.Index(r.calls, "sudo -n rm -f -- "+grant); i != 0 {
		t.Fatalf("the grant was not removed first: %v", r.calls)
	}
}

func TestAGrantThatCannotBeRemovedIsPending(t *testing.T) {
	r := &grantRunner{rmFails: true}
	eng, grant := grantEngine(t, r)
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Pending, func(p string) bool { return strings.Contains(p, "sudo rm "+grant) }) {
		t.Fatalf("pending = %q, want the grant and how to remove it", rep.Pending)
	}
}

// The child a root run hands over runs with its grant on purpose: it never removes it.
func TestTheHandedOffChildKeepsItsGrant(t *testing.T) {
	r := &grantRunner{}
	eng, grant := grantEngine(t, r)
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, HandoffChild: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(grant); err != nil {
		t.Fatalf("the child removed its own grant: %v", err)
	}
}

func TestDoctorWarnsAboutAGrantLeftBehind(t *testing.T) {
	eng, grant := grantEngine(t, &grantRunner{})
	rep, err := eng.Doctor(umbra.Selection{Mode: umbra.ModePersonal})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(rep.Checks, func(c umbra.CheckResult) bool { return strings.Contains(c.Message, grant) })
	if i < 0 || rep.Checks[i].Status != umbra.CheckWarn || !strings.Contains(rep.Checks[i].Hint, "sudo rm "+grant) {
		t.Fatalf("checks = %+v, want a warning about %s", rep.Checks, grant)
	}
	if err := os.Remove(grant); err != nil {
		t.Fatal(err)
	}
	rep, _ = eng.Doctor(umbra.Selection{Mode: umbra.ModePersonal})
	if slices.ContainsFunc(rep.Checks, func(c umbra.CheckResult) bool { return strings.Contains(c.Message, "umbra-setup-") }) {
		t.Fatalf("a warning without a grant: %+v", rep.Checks)
	}
}
