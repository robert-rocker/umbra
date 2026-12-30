package winsys

import (
	"context"
	"fmt"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
)

// ScriptPolicy is the execution policy a new PowerShell 7 window starts with.
type ScriptPolicy struct {
	Policy string // Restricted, AllSigned, RemoteSigned, Unrestricted or Bypass
	Scope  string // the scope that sets it; "" when none does and Windows' default applies
}

// policyScopes are the scopes that decide it, the strongest first. Process is left out: it only
// holds what the process that asks was started with.
var policyScopes = []string{"MachinePolicy", "UserPolicy", "CurrentUser", "LocalMachine"}

// ReadScriptPolicy asks pwsh for its policies. Reading them runs no script, so no policy stops it.
func ReadScriptPolicy(ctx context.Context, r providers.Runner) (ScriptPolicy, error) {
	out, err := r.Run(ctx, "pwsh", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command",
		`Get-ExecutionPolicy -List | ForEach-Object { '{0}={1}' -f $_.Scope, $_.ExecutionPolicy }`)
	if err != nil {
		return ScriptPolicy{}, fmt.Errorf("read the PowerShell execution policy: %w", err)
	}
	set := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if scope, policy, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			set[scope] = policy
		}
	}
	if len(set) == 0 {
		return ScriptPolicy{}, fmt.Errorf("read the PowerShell execution policy: no answer in %q", strings.TrimSpace(out))
	}
	for _, scope := range policyScopes {
		if p := set[scope]; p != "" && p != "Undefined" {
			return ScriptPolicy{Policy: p, Scope: scope}, nil
		}
	}
	return ScriptPolicy{Policy: "Restricted"}, nil
}

// Blocks reports whether the policy keeps Umbra's unsigned profile from running.
func (p ScriptPolicy) Blocks() bool { return p.Policy == "Restricted" || p.Policy == "AllSigned" }

// ByGroupPolicy reports whether the organization sets it: no command-line flag changes it then.
func (p ScriptPolicy) ByGroupPolicy() bool {
	return p.Scope == "MachinePolicy" || p.Scope == "UserPolicy"
}

// NeedsFlag reports whether the Umbra profile must ask for RemoteSigned itself. A Group Policy
// would ignore that, and AllSigned is a choice someone made: neither is worked around.
func (p ScriptPolicy) NeedsFlag() bool { return p.Policy == "Restricted" && !p.ByGroupPolicy() }

// GroupPolicyNotice says what a blocking Group Policy means and what to do about it.
func (p ScriptPolicy) GroupPolicyNotice() string {
	return fmt.Sprintf("Group Policy (%s: %s) stops unsigned scripts, so PowerShell 7 can't load Umbra's profile. "+
		"Ask your IT team to allow RemoteSigned for PowerShell 7, or set up a Linux distro instead: WSL is not affected.", p.Scope, p.Policy)
}

// PowerShellCommandline is the command line of the Umbra PowerShell 7 terminal profile.
func PowerShellCommandline(p ScriptPolicy) string {
	if p.NeedsFlag() {
		return "pwsh.exe -NoLogo -ExecutionPolicy RemoteSigned"
	}
	return "pwsh.exe -NoLogo"
}
