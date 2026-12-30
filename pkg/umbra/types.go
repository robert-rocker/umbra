// Package umbra defines the stable, stdlib-only public contract shared by
// cmd/umbra and the localized tui/ module (ADR 0050).
//
// This package must remain pure (Rule A2): it never performs OS, filesystem,
// network, or wall-clock I/O.
package umbra

import (
	"context"
	"fmt"
	"strings"
)

// OS identifies the host operating system family.
type OS string

const (
	OSLinux   OS = "linux"
	OSDarwin  OS = "darwin"
	OSWindows OS = "windows"
	OSUnknown OS = "unknown"
)

// Target identifies the concrete Umbra execution target.
type Target string

const (
	TargetLinuxNative Target = "linux-native"
	TargetWSL         Target = "wsl"
	TargetOmarchy     Target = "omarchy"
	TargetMacOS       Target = "macos"
	TargetWindows     Target = "windows"
	TargetUnsupported Target = "unsupported"
)

// Distro identifies the Linux distribution when OS is linux.
type Distro string

const (
	DistroUbuntu  Distro = "ubuntu"
	DistroDebian  Distro = "debian"
	DistroArch    Distro = "arch"
	DistroFedora  Distro = "fedora"
	DistroOmarchy Distro = "omarchy"
	DistroNone    Distro = "none"
	DistroUnknown Distro = "unknown"
)

// Mode is the strict personal vs. work boundary of an environment (ADR 0007, 0050, 0055).
type Mode string

const (
	ModePersonal Mode = "personal"
	ModeWork     Mode = "work"
)

// ParseMode validates and normalizes a Mode name.
func ParseMode(raw string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ModePersonal):
		return ModePersonal, nil
	case string(ModeWork):
		return ModeWork, nil
	default:
		return "", fmt.Errorf("invalid mode %q: must be %q or %q", raw, ModePersonal, ModeWork)
	}
}

// ThemeVariant identifies one of the three Umbra color map variants (ADR 0025).
type ThemeVariant string

const (
	ThemeUmbra ThemeVariant = "umbra"
	ThemeVoid  ThemeVariant = "void"
	ThemeLux   ThemeVariant = "lux"
)

// ParseThemeVariant validates and normalizes a theme variant name.
func ParseThemeVariant(raw string) (ThemeVariant, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ThemeUmbra):
		return ThemeUmbra, nil
	case string(ThemeVoid):
		return ThemeVoid, nil
	case string(ThemeLux):
		return ThemeLux, nil
	default:
		return "", fmt.Errorf("invalid theme %q: must be %q, %q, or %q", raw, ThemeUmbra, ThemeVoid, ThemeLux)
	}
}

// PromptStyle identifies an orthogonal Starship prompt layout (ADR 0069).
type PromptStyle string

const (
	PromptEclipse PromptStyle = "eclipse"
	PromptZen     PromptStyle = "zen"
	PromptCapsule PromptStyle = "capsule"
	PromptOrbit   PromptStyle = "orbit"
)

// AllPromptStyles lists the supported prompt styles in display order.
func AllPromptStyles() []PromptStyle {
	return []PromptStyle{PromptEclipse, PromptZen, PromptCapsule, PromptOrbit}
}

// ParsePromptStyle validates and normalizes a prompt style name; empty means PromptEclipse.
func ParsePromptStyle(raw string) (PromptStyle, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(PromptEclipse):
		return PromptEclipse, nil
	case string(PromptZen):
		return PromptZen, nil
	case string(PromptCapsule):
		return PromptCapsule, nil
	case string(PromptOrbit):
		return PromptOrbit, nil
	default:
		return "", fmt.Errorf("invalid prompt style %q: must be %q, %q, %q, or %q", raw, PromptEclipse, PromptZen, PromptCapsule, PromptOrbit)
	}
}

// Profile is a named set of catalog tools to install: minimal ⊂ default ⊂ full (setup v2, D20).
type Profile string

const (
	ProfileMinimal Profile = "minimal"
	ProfileDefault Profile = "default"
	ProfileFull    Profile = "full"
)

// ParseProfile validates and normalizes a profile name; empty means ProfileDefault.
func ParseProfile(raw string) (Profile, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ProfileDefault):
		return ProfileDefault, nil
	case string(ProfileMinimal):
		return ProfileMinimal, nil
	case string(ProfileFull):
		return ProfileFull, nil
	default:
		return "", fmt.Errorf("invalid profile %q: must be %q, %q, or %q", raw, ProfileMinimal, ProfileDefault, ProfileFull)
	}
}

// ToolDelta is what a person changed from a profile: catalog ids to add and to remove.
type ToolDelta struct {
	Add    []string `json:"add,omitempty"`
	Remove []string `json:"remove,omitempty"`
}

// StageName names one stage of a setup run, in the order setup runs them (setup v2, §6.3).
type StageName string

const (
	StageDetect StageName = "detect"
	StageBase   StageName = "base"
	StageTools  StageName = "tools"
	StageConfig StageName = "config"
	StageUser   StageName = "user"
	StageShell  StageName = "shell"
	StageAI     StageName = "ai"
	StageAgents StageName = "agents"
	StageLogins StageName = "logins"
	StageReport StageName = "report"
)

// StageStatus is how one stage of a run ended.
type StageStatus string

const (
	StageOK      StageStatus = "ok"
	StagePartial StageStatus = "partial" // some items failed; the run went on
	StageFailed  StageStatus = "failed"  // the whole stage failed
	StageSkipped StageStatus = "skipped" // done in an earlier run (resume)
	StageNotRun  StageStatus = "not_run" // after a fatal failure
)

// StageResult is one stage's outcome: its status, how long it took, what it did and what failed.
// Timed is false for stages the install time leaves out (detect).
type StageResult struct {
	Name     StageName      `json:"name"`
	Status   StageStatus    `json:"status"`
	Seconds  float64        `json:"seconds"`
	Timed    bool           `json:"timed"`
	Counts   map[string]int `json:"counts,omitempty"`
	Failures []string       `json:"failures,omitempty"`
}

// SetupManifestVersion is the manifest format this engine reads; a newer one is refused and
// versions 1 and 2 migrate on load (ADR 0069).
const SetupManifestVersion = 3

// ShellName is a login shell setup can install and configure.
type ShellName string

const (
	ShellFish ShellName = "fish"
	ShellZsh  ShellName = "zsh"
	ShellBash ShellName = "bash"
)

// SetupUser is the Linux user the user stage creates (or only names, when Create is false).
type SetupUser struct {
	Name   string `json:"name"`
	Create bool   `json:"create"`
}

// SetupShell is the shell stage's choice. A nil MakeDefault reads as true (except on Omarchy,
// which keeps its login shell).
type SetupShell struct {
	Name        ShellName `json:"name"`
	MakeDefault *bool     `json:"make_default,omitempty"`
}

// SetupAI is the AI stage's choice. A nil Tools means the profile's ai-category tools; an empty
// non-nil Tools means none.
type SetupAI struct {
	Tools     []string   `json:"tools"`
	MDSources []MDSource `json:"md_sources"`
}

// MDSource is one instruction file for an agent: Source is a path, an https:// URL, gist:<id>
// or repo:<owner>/<repo>/<path>; Agent is claude or opencode.
type MDSource struct {
	Source string `json:"source"`
	Agent  string `json:"agent"`
}

// SetupAgents is the agents stage's choice.
type SetupAgents struct {
	Orchestrator bool `json:"orchestrator"`
	// Later leaves the Orchestrator's files in place without syncing or configuring them: the
	// report says how. It is written only when true, so other manifests read as before.
	Later bool `json:"later,omitempty"`
}

// SetupManifest records what a person chose for `umbra setup` (setup v2, D14): never the Mode,
// which stays in its own file (ADR 0055), and never a password or a token.
type SetupManifest struct {
	Version int          `json:"version"`
	Theme   ThemeVariant `json:"theme"`
	Prompt  PromptStyle  `json:"prompt,omitempty"`
	Lang    string       `json:"lang,omitempty"`
	Profile Profile      `json:"profile"`
	Tools   ToolDelta    `json:"tools"`
	User    *SetupUser   `json:"user,omitempty"`
	Shell   SetupShell   `json:"shell"`
	AI      SetupAI      `json:"ai"`
	Agents  SetupAgents  `json:"agents"`
	Logins  []string     `json:"logins,omitempty"`
}

// SetupSecrets are the values a run needs and never stores: every field is excluded from JSON.
type SetupSecrets struct {
	UserPassword string `json:"-"`
	SudoPassword string `json:"-"`
	JiraToken    string `json:"-"`
	JiraEmail    string `json:"-"`
}

// LoginStep is one interactive login the logins stage hands to the caller.
type LoginStep struct {
	ID      string   `json:"id"`
	Command []string `json:"command"`
	Done    bool     `json:"done"`
}

// SetupOptions tunes one setup run. Mode is only for a first run, when no Mode is stored.
type SetupOptions struct {
	Mode    Mode
	DryRun  bool
	Resume  bool
	Secrets SetupSecrets
	// Login runs one interactive login; nil leaves the logins pending.
	Login func(LoginStep) error `json:"-"`
	// Events asks for per-item events during the run.
	Events bool
	// Until, when set, is the last stage to run; the later ones are not_run, not failed.
	Until StageName
	// Context, when set, cancels the run: the stages after the running one are not_run, and a run
	// handed to a user is stopped with its sudo grant revoked. A caller that sets it owns the
	// signals (the engine installs no handler); nil runs to the end, and a root run turns
	// SIGINT and SIGTERM into a cancel.
	Context context.Context `json:"-"`
	// HandoffChild marks the run a root run handed off to (`umbra setup --handoff-child`, set by
	// the parent only). With a nil Context it keeps turning every SIGINT, SIGTERM and SIGHUP into
	// the one cancel, so the parent's SIGTERM after a terminal's Ctrl+C stops it at the next
	// stage instead of killing it; an interactive user's run dies on the second signal.
	HandoffChild bool `json:"-"`
}

// SetupReport is what a setup run did: each stage, the install time (the sum of the timed
// stages, in seconds) and whether everything succeeded.
type SetupReport struct {
	Mode     Mode          `json:"mode"`
	Manifest SetupManifest `json:"manifest"`
	Stages   []StageResult `json:"stages"`
	Seconds  float64       `json:"seconds"`
	OK       bool          `json:"ok"`
	Doctor   *DoctorReport `json:"doctor,omitempty"`
	Pending  []string      `json:"pending,omitempty"`
	LogPath  string        `json:"log_path,omitempty"`
}

// SetupChange is one planned difference; Kind is add, remove or change.
type SetupChange struct {
	Kind   string `json:"kind"`
	Item   string `json:"item"`
	Detail string `json:"detail,omitempty"`
}

// StagePlan lists what one stage would change.
type StagePlan struct {
	Name    StageName     `json:"name"`
	Changes []SetupChange `json:"changes"`
}

// SetupPlan is what a setup run would change, stage by stage.
type SetupPlan struct {
	Stages []StagePlan `json:"stages"`
	// NeedsRoot is true when the run has work that runs as root (packages, the login shell), so
	// a person who is not root needs sudo, even when the stages show no change.
	NeedsRoot bool `json:"needs_root,omitempty"`
	// NewUser is true when the run, as root, creates the manifest's user (it does not exist
	// yet), so it needs that user's password.
	NewUser bool `json:"new_user,omitempty"`
}

// CatalogTool is one catalog tool as the setup screens show it.
type CatalogTool struct {
	ID          string    `json:"id"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Profiles    []Profile `json:"profiles"`
	WorkSafe    bool      `json:"work_safe"`
	// Login is true when the tool has a guided login, so its id may be listed in Logins.
	Login bool `json:"login,omitempty"`
}

// SetupCatalog is what a person can choose from in setup.
type SetupCatalog struct {
	Tools    []CatalogTool `json:"tools"`
	Profiles []Profile     `json:"profiles"`
	Shells   []ShellName   `json:"shells"`
	Prompts  []PromptStyle `json:"prompts,omitempty"`
	AITools  []string      `json:"ai_tools"`
}

// DistroOption is one distro family the Windows setup offers: Online is the wsl.exe name Pick
// resolves ("" while WSL is off, when the online list cannot be read) and Existing lists every
// installed distro of that family in `wsl --list --quiet` order.
type DistroOption struct {
	Family   string   `json:"family"`
	Online   string   `json:"online"`
	Existing []string `json:"existing,omitempty"`
	Label    string   `json:"label"`
}

// HasExisting reports whether at least one distro of this family is installed.
func (d DistroOption) HasExisting() bool { return len(d.Existing) > 0 }

// WindowsState is what the Windows setup screens start from.
type WindowsState struct {
	WSLEnabled           bool           `json:"wsl_enabled"`
	WSLVersion           string         `json:"wsl_version,omitempty"`
	SupportsNamedInstall bool           `json:"supports_named_install,omitempty"`
	AllInstalled         []string       `json:"all_installed,omitempty"`
	Distros              []DistroOption `json:"distros"`
	// Theme is the saved theme, or ThemeUmbra.
	Theme ThemeVariant `json:"theme"`
	// Prompt is the saved prompt style, for the handoff; empty when none was chosen.
	Prompt PromptStyle `json:"prompt,omitempty"`
	// Resuming is true when a restart was pending: setup continues where it stopped.
	Resuming bool `json:"resuming"`
	// Distro is the distro name chosen or installed, from the saved state.
	Distro string `json:"distro,omitempty"`
	// Ready is true when the Windows phases are done and the handoff to the distro is pending.
	Ready bool `json:"ready"`
	// ManifestPath is the saved absolute path of `umbra setup --manifest`, for the handoff
	// after a restart; empty when none was given.
	ManifestPath string `json:"manifest_path,omitempty"`
}

// WindowsManifest is what a person chose for the Windows phases. Terminal (the font and the
// Windows Terminal fragment) is on by default: callers set it true unless asked not to.
type WindowsManifest struct {
	Family     string       `json:"family"`
	DistroName string       `json:"distro_name,omitempty"`
	DistroMode string       `json:"distro_mode,omitempty"` // "into" | "new"
	Theme      ThemeVariant `json:"theme"`
	Prompt     PromptStyle  `json:"prompt,omitempty"`
	Terminal   bool         `json:"terminal"`
	// ManifestPath is the absolute path of `umbra setup --manifest` (never its password): it is
	// saved, so the handoff after a restart can still copy the manifest into the distro.
	ManifestPath string `json:"manifest_path,omitempty"`
}

// WindowsPhase is one Windows phase (wsl_enable, distro_install, terminal): its status (ok,
// fail, skipped), how long it took and what it says. The phases are never part of the clock.
type WindowsPhase struct {
	Name    string  `json:"name"`
	Status  string  `json:"status"`
	Seconds float64 `json:"seconds"`
	Message string  `json:"message,omitempty"`
}

// WindowsReport is what WindowsSetup did. RestartNeeded means WSL was enabled and Windows must
// restart; setup continues after the next sign-in.
type WindowsReport struct {
	Phases        []WindowsPhase `json:"phases"`
	RestartNeeded bool           `json:"restart_needed"`
	Distro        string         `json:"distro,omitempty"`
	Font          string         `json:"font,omitempty"`
	// FontReason says why Font is the fallback face (the pinned font was not installed).
	FontReason string   `json:"font_reason,omitempty"`
	Hints      []string `json:"hints,omitempty"`
	LogPath    string   `json:"log_path,omitempty"`
}

// Environment describes the detected host machine state.
type Environment struct {
	OS             OS              `json:"os"`
	Arch           string          `json:"arch"`
	Target         Target          `json:"target"`
	Distro         Distro          `json:"distro"`
	Shell          string          `json:"shell"`
	PackageManager string          `json:"package_manager"`
	IsWSL          bool            `json:"is_wsl"`
	IsOmarchy      bool            `json:"is_omarchy"`
	HasMise        bool            `json:"has_mise"`
	Tools          map[string]bool `json:"tools"`
	HomeDir        string          `json:"home_dir"`
	ConfigDir      string          `json:"config_dir"`
	StateDir       string          `json:"state_dir"`
	// IsRoot is true when Umbra runs as root (never on Windows).
	IsRoot bool `json:"is_root"`
	// User is the login name from USER, else LOGNAME.
	User string `json:"user"`
	// SudoCached is true when not root and `sudo -n true` succeeds: no password is needed.
	SudoCached bool `json:"sudo_cached"`
}

// Supported reports whether this environment has a supported Umbra target.
func (e Environment) Supported() bool {
	return e.Target != "" && e.Target != TargetUnsupported && e.OS != OSUnknown
}

// Selection captures the user's desired configuration options.
type Selection struct {
	Mode       Mode         `json:"mode"`
	Theme      ThemeVariant `json:"theme"`
	Prompt     PromptStyle  `json:"prompt,omitempty"`
	Components []string     `json:"components,omitempty"`
	Skip       []string     `json:"skip,omitempty"`
	SkipTools  bool         `json:"skip_tools,omitempty"`
	// Tools, when not nil, is the exact list of catalog ids to install (setup's resolved
	// profile), in order; component selection and Skip no longer choose tools. Empty installs none.
	Tools []string `json:"tools,omitempty"`
}

// ActionKind classifies a single reconciliation step in a Plan.
type ActionKind string

const (
	ActionInstallPackage ActionKind = "install_package"
	ActionInstallTool    ActionKind = "install_tool"
	ActionLinkConfig     ActionKind = "link_config"
	ActionConfigureOS    ActionKind = "configure_os"
	ActionSkip           ActionKind = "skip"
)

// Action represents one deterministic, inspectable step in a Plan.
type Action struct {
	ID        string     `json:"id"`
	Kind      ActionKind `json:"kind"`
	Component string     `json:"component"`
	Provider  string     `json:"provider"`
	Target    string     `json:"target"`
	Summary   string     `json:"summary"`
	Reason    string     `json:"reason,omitempty"`
	NoOp      bool       `json:"noop"`
}

// Plan is the deterministic result of reconciling Environment + Selection against manifests.
type Plan struct {
	Environment Environment `json:"environment"`
	Selection   Selection   `json:"selection"`
	Actions     []Action    `json:"actions"`
	Warnings    []string    `json:"warnings,omitempty"`
}

// PendingCount returns the number of actions that will make changes when applied.
func (p Plan) PendingCount() int {
	n := 0
	for _, a := range p.Actions {
		if !a.NoOp && a.Kind != ActionSkip {
			n++
		}
	}
	return n
}

// NoOpCount returns the number of actions that are already satisfied or skipped.
func (p Plan) NoOpCount() int {
	return len(p.Actions) - p.PendingCount()
}

// CheckStatus represents the outcome of a single doctor check.
type CheckStatus string

const (
	CheckPass CheckStatus = "pass"
	CheckWarn CheckStatus = "warn"
	CheckFail CheckStatus = "fail"
)

// CheckResult is one diagnostic item in a DoctorReport.
type CheckResult struct {
	Name     string      `json:"name"`
	Category string      `json:"category"`
	Status   CheckStatus `json:"status"`
	Message  string      `json:"message"`
	Hint     string      `json:"hint,omitempty"`
}

// DoctorReport summarizes environment health and policy compliance.
type DoctorReport struct {
	Environment Environment   `json:"environment"`
	Mode        Mode          `json:"mode"`
	Checks      []CheckResult `json:"checks"`
}

// OK reports true when no check has status CheckFail.
func (r DoctorReport) OK() bool {
	for _, c := range r.Checks {
		if c.Status == CheckFail {
			return false
		}
	}
	return true
}

// Event is a structured progress update emitted during execution (consumed by CLI and tui/).
//
// Phase "stage" marks a setup stage: ActionID is the stage name, Status is "running" when it
// starts and its outcome (ok, partial, failed, skipped, not_run) when it ends, with Seconds.
type Event struct {
	Phase    string `json:"phase"`
	ActionID string `json:"action_id,omitempty"`
	Status   string `json:"status"`
	Message  string `json:"message"`
	// Seconds is how long a stage took; only the end event of a "stage" event pair has it.
	Seconds float64 `json:"seconds,omitempty"`
}

// EventHandler receives structured execution events during Apply and Uninstall.
type EventHandler func(Event)

// DiffEntry describes the reconciliation state of a single managed config file.
type DiffEntry struct {
	ID        string `json:"id"`
	Component string `json:"component"`
	Dest      string `json:"dest"`
	Status    string `json:"status"` // create, update, conflict, unchanged
	Detail    string `json:"detail,omitempty"`
}

// DiffReport summarizes pending config changes before Apply.
type DiffReport struct {
	Environment Environment `json:"environment"`
	Selection   Selection   `json:"selection"`
	Entries     []DiffEntry `json:"entries"`
}

// PendingCount returns the number of entries that are not unchanged.
func (d DiffReport) PendingCount() int {
	n := 0
	for _, e := range d.Entries {
		if e.Status != "unchanged" {
			n++
		}
	}
	return n
}

// ApplyOptions controls execution behavior of Engine.Apply.
type ApplyOptions struct {
	DryRun        bool `json:"dry_run,omitempty"`
	Force         bool `json:"force,omitempty"`
	SkipPackages  bool `json:"skip_packages,omitempty"`
	SkipTools     bool `json:"skip_tools,omitempty"`
	PreferSymlink bool `json:"prefer_symlink,omitempty"`
}

// ApplyResult summarizes the outcome of Engine.Apply.
type ApplyResult struct {
	Plan              Plan `json:"plan"`
	DryRun            bool `json:"dry_run"`
	PackagesInstalled int  `json:"packages_installed"`
	ToolsInstalled    int  `json:"tools_installed"`
	ConfigsChanged    int  `json:"configs_changed"`
	ConfigsUnchanged  int  `json:"configs_unchanged"`
	ConfigsBackedUp   int  `json:"configs_backed_up"`
	OSHooksChanged    int  `json:"os_hooks_changed"`
}

// UninstallResult summarizes files removed and backups restored by Engine.Uninstall.
type UninstallResult struct {
	Removed      []string `json:"removed,omitempty"`
	Restored     []string `json:"restored,omitempty"`
	CleanedHooks []string `json:"cleaned_hooks,omitempty"`
}

// ModeStatus reports the environment's stored Mode (ADR 0055).
type ModeStatus struct {
	// Mode is the stored Mode, or "" when none is set.
	Mode Mode `json:"mode"`
	// Legacy lists earlier records of a Mode that are no longer read, such as a version 1
	// ledger's profile or the `um mode` file, so the operator can adopt one with `umbra mode set`.
	Legacy []LegacyMode `json:"legacy,omitempty"`
}

// LegacyMode is one earlier record of a Mode.
type LegacyMode struct {
	Source string `json:"source"`
	Mode   Mode   `json:"mode"`
}

// ModeChange is what `umbra mode set` would do (Applied false) or did (Applied true).
type ModeChange struct {
	From Mode `json:"from"` // "" on an environment with no Mode yet
	To   Mode `json:"to"`
	// Plan is the plan in the new Mode.
	Plan Plan `json:"plan"`
	// Install holds the package and tool actions that will be installed.
	Install []Action `json:"install,omitempty"`
	// Configs holds the managed files that will be written or changed.
	Configs []DiffEntry `json:"configs,omitempty"`
	// Remove holds the managed files that leave, because the new Mode does not select them.
	Remove []string `json:"remove,omitempty"`
	// Restore holds the files whose pre-Umbra version comes back when they leave.
	Restore []string `json:"restore,omitempty"`
	// LeftInstalled holds packages and tools of the old Mode that the new Mode does not select.
	// Umbra never uninstalls software: they stay until the operator removes them.
	LeftInstalled []Action `json:"left_installed,omitempty"`
	Applied       bool     `json:"applied"`
	// Result is set once the change is applied.
	Result *ApplyResult `json:"result,omitempty"`
}

// ErrNoMode means the environment has no Mode and the caller named none (ADR 0055).
var ErrNoMode = fmt.Errorf("this environment has no Mode: pass --mode personal|work for the first bootstrap, or run `umbra mode set personal|work`")

// ModeMismatchError means a command named a Mode other than the environment's.
type ModeMismatchError struct {
	Stored, Asked Mode
}

func (e ModeMismatchError) Error() string {
	return fmt.Sprintf("this environment is in %s Mode, not %s; change it only with `umbra mode set %s`, which shows what changes first (ADR 0055)", e.Stored, e.Asked, e.Asked)
}

// Engine is the primary facade consumed by cmd/umbra and tui/.
//
// Mode (ADR 0055): a Selection with an empty Mode takes the stored one, and ErrNoMode when there
// is none. Diff, Doctor and Apply refuse a Mode other than the stored one (ModeMismatchError);
// Plan is a preview and accepts any. Apply records the Mode on an environment that has none.
// Only ChangeMode changes a stored Mode.
type Engine interface {
	Detect() (Environment, error)
	Plan(sel Selection) (Plan, error)
	Doctor(sel Selection) (DoctorReport, error)
	Diff(sel Selection) (DiffReport, error)
	Apply(sel Selection, opts ApplyOptions, emit EventHandler) (ApplyResult, error)
	Uninstall(emit EventHandler) (UninstallResult, error)
	// Mode reads the stored Mode and any legacy records.
	Mode() (ModeStatus, error)
	// PlanModeChange computes what changing to sel.Mode would do, changing nothing.
	PlanModeChange(sel Selection) (ModeChange, error)
	// ChangeMode applies the change PlanModeChange describes and records the new Mode.
	ChangeMode(sel Selection, opts ApplyOptions, emit EventHandler) (ModeChange, error)
	// Setup runs the stages for a manifest: the Mode is the stored one, or opts.Mode on a first
	// run (recorded then, as Apply does). It returns the report even when a stage failed.
	Setup(m SetupManifest, opts SetupOptions, emit EventHandler) (SetupReport, error)
	// LoadSetupManifest reads the saved manifest; false means there is none yet.
	LoadSetupManifest() (SetupManifest, bool, error)
	// SaveSetupManifest writes the manifest atomically.
	SaveSetupManifest(m SetupManifest) error
	// SetupCatalog lists what setup can install and choose.
	SetupCatalog() (SetupCatalog, error)
	// PlanSetup computes what Setup would change, changing nothing.
	PlanSetup(m SetupManifest, opts SetupOptions) (SetupPlan, error)
	// WindowsState reads WSL, the distros on offer and the saved Windows state; it is an error
	// on a host that is not Windows.
	WindowsState() (WindowsState, error)
	// WindowsSetup runs the Windows phases: it enables WSL (then stops for a restart), installs
	// or reuses the distro and installs the terminal font and fragment.
	WindowsSetup(m WindowsManifest, emit EventHandler) (WindowsReport, error)
	// Cheats searches Umbra's offline cheatsheet index (curated catalog, mise tools, user markdown, and local tealdeer).
	Cheats(opts CheatOptions) ([]CheatEntry, error)
	// CheatLookup fetches a single cheatsheet entry offline, or via cheat.sh when online is explicitly true.
	CheatLookup(ctx context.Context, query string, online bool) (CheatEntry, error)
	// ListTools returns the catalog with selection, installation, and Mode-policy status.
	ListTools() ([]ToolInfo, error)
	// MutateTools adds and/or removes catalog tools in manifest.json and invokes mise.
	MutateTools(add, remove []string, dryRun bool, emit EventHandler) (ToolMutationResult, error)
	// Clean prunes unused mise installs, old setup logs, orphaned backups, and optionally caches.
	Clean(opts CleanOptions) (CleanResult, error)
	// UpdateTools updates mise tools (locked by default, floating when Latest is true), shell plugins, and tealdeer.
	UpdateTools(ctx context.Context, opts UpdateOptions, emit EventHandler) (UpdateToolsResult, error)
}

// CheatCategory identifies a section of Umbra's Spotlight cheatsheet (ADR 0070).
type CheatCategory string

const (
	CheatAll    CheatCategory = "all"
	CheatUmbra  CheatCategory = "umbra"
	CheatTools  CheatCategory = "tools"
	CheatKeys   CheatCategory = "keys"
	CheatTLDR   CheatCategory = "tldr"
	CheatCustom CheatCategory = "custom"
	CheatOnline CheatCategory = "online"
)

// ParseCheatCategory normalizes a cheatsheet category filter; empty means CheatAll.
func ParseCheatCategory(raw string) (CheatCategory, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(CheatAll):
		return CheatAll, nil
	case string(CheatUmbra):
		return CheatUmbra, nil
	case string(CheatTools):
		return CheatTools, nil
	case string(CheatKeys):
		return CheatKeys, nil
	case string(CheatTLDR):
		return CheatTLDR, nil
	case string(CheatCustom):
		return CheatCustom, nil
	case string(CheatOnline):
		return CheatOnline, nil
	default:
		return "", fmt.Errorf("invalid category %q: must be all, umbra, tools, keys, tldr, custom, or online", raw)
	}
}

// CheatEntry is one searchable item in `umbra cheat` / `umbra-tui spotlight`.
type CheatEntry struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Category CheatCategory `json:"category"`
	Summary  string        `json:"summary"`
	Command  string        `json:"command,omitempty"`
	Body     string        `json:"body,omitempty"`
	Tags     []string      `json:"tags,omitempty"`
	Source   string        `json:"source,omitempty"`
}

// CheatOptions filters the offline cheatsheet index.
type CheatOptions struct {
	Query    string        `json:"query,omitempty"`
	Category CheatCategory `json:"category,omitempty"`
}

// ToolInfo summarizes a catalog tool's state for `umbra tool list|info`.
type ToolInfo struct {
	ID             string   `json:"id"`
	Component      string   `json:"component"`
	MisePkg        string   `json:"mise_pkg"`
	Command        string   `json:"command,omitempty"`
	Description    string   `json:"description"`
	WorkSafe       bool     `json:"work_safe"`
	Selected       bool     `json:"selected"`
	Installed      bool     `json:"installed"`
	ProfileDefault bool     `json:"profile_default"`
	DependsOn      []string `json:"depends_on,omitempty"`
	BlockedReason  string   `json:"blocked_reason,omitempty"`
}

// ToolMutationResult reports the outcome of `umbra tool add|remove`.
type ToolMutationResult struct {
	Added       []string      `json:"added,omitempty"`
	Removed     []string      `json:"removed,omitempty"`
	Installed   []string      `json:"installed,omitempty"`
	Uninstalled []string      `json:"uninstalled,omitempty"`
	DryRun      bool          `json:"dry_run"`
	Manifest    SetupManifest `json:"manifest"`
}

// CleanOptions configures `umbra clean`.
type CleanOptions struct {
	Cache  bool `json:"cache,omitempty"`
	DryRun bool `json:"dry_run,omitempty"`
}

// CleanResult reports what `umbra clean` removed or would remove.
type CleanResult struct {
	DryRun         bool     `json:"dry_run"`
	MisePruned     bool     `json:"mise_pruned"`
	CacheCleared   bool     `json:"cache_cleared"`
	LogsRemoved    []string `json:"logs_removed,omitempty"`
	BackupsRemoved []string `json:"backups_removed,omitempty"`
	BytesFreed     int64    `json:"bytes_freed"`
}

// UpdateOptions configures `umbra update --tools`.
type UpdateOptions struct {
	Tools  bool `json:"tools,omitempty"`
	Latest bool `json:"latest,omitempty"`
	Check  bool `json:"check,omitempty"`
	DryRun bool `json:"dry_run,omitempty"`
}

// UpdateToolsResult reports the outcome of updating tools, shell plugins, and tealdeer.
type UpdateToolsResult struct {
	Mode         string   `json:"mode"`
	CheckOnly    bool     `json:"check_only,omitempty"`
	DryRun       bool     `json:"dry_run,omitempty"`
	MiseUpdated  bool     `json:"mise_updated"`
	ShellPlugins int      `json:"shell_plugins,omitempty"`
	TLDRUpdated  bool     `json:"tldr_updated"`
	Outdated     []string `json:"outdated,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
}

