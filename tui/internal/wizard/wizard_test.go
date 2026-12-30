package wizard

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
)

type fakeEngine struct {
	env    umbra.Environment
	mode   umbra.Mode
	plan   umbra.Plan
	res    umbra.ApplyResult
	doctor umbra.DoctorReport

	manifest    umbra.SetupManifest // what LoadSetupManifest returns, when hasManifest
	hasManifest bool
	catalog     umbra.SetupCatalog
	setupPlan   umbra.SetupPlan
	saved       []byte // the JSON SaveSetupManifest was handed
	saves       int
	planned     umbra.SetupManifest

	// The Windows setup: what WindowsState and WindowsSetup answer, and the manifests it got.
	winState umbra.WindowsState
	winRep   umbra.WindowsReport
	winErr   error
	winGot   []umbra.WindowsManifest
	winEvs   []umbra.Event // emitted by WindowsSetup before it returns
}

func (f *fakeEngine) Detect() (umbra.Environment, error) { return f.env, nil }
func (f *fakeEngine) Plan(sel umbra.Selection) (umbra.Plan, error) {
	p := f.plan
	p.Environment = f.env
	p.Selection = sel
	return p, nil
}
func (f *fakeEngine) Doctor(sel umbra.Selection) (umbra.DoctorReport, error) {
	d := f.doctor
	d.Environment = f.env
	d.Mode = sel.Mode
	return d, nil
}
func (f *fakeEngine) Diff(sel umbra.Selection) (umbra.DiffReport, error) {
	return umbra.DiffReport{Environment: f.env, Selection: sel}, nil
}
func (f *fakeEngine) Apply(sel umbra.Selection, opts umbra.ApplyOptions, _ umbra.EventHandler) (umbra.ApplyResult, error) {
	r := f.res
	r.DryRun = opts.DryRun
	return r, nil
}
func (f *fakeEngine) Mode() (umbra.ModeStatus, error) { return umbra.ModeStatus{Mode: f.mode}, nil }
func (f *fakeEngine) PlanModeChange(sel umbra.Selection) (umbra.ModeChange, error) {
	return umbra.ModeChange{From: f.mode, To: sel.Mode}, nil
}
func (f *fakeEngine) ChangeMode(sel umbra.Selection, _ umbra.ApplyOptions, _ umbra.EventHandler) (umbra.ModeChange, error) {
	f.mode = sel.Mode
	return umbra.ModeChange{To: sel.Mode, Applied: true}, nil
}
func (f *fakeEngine) Uninstall(_ umbra.EventHandler) (umbra.UninstallResult, error) {
	return umbra.UninstallResult{}, nil
}
func (f *fakeEngine) LoadSetupManifest() (umbra.SetupManifest, bool, error) {
	return f.manifest, f.hasManifest, nil
}
func (f *fakeEngine) SaveSetupManifest(m umbra.SetupManifest) error {
	raw, err := json.Marshal(m)
	f.saved, f.saves = raw, f.saves+1
	return err
}
func (f *fakeEngine) SetupCatalog() (umbra.SetupCatalog, error) { return f.catalog, nil }
func (f *fakeEngine) PlanSetup(m umbra.SetupManifest, _ umbra.SetupOptions) (umbra.SetupPlan, error) {
	f.planned = m
	return f.setupPlan, nil
}

func (f *fakeEngine) Setup(umbra.SetupManifest, umbra.SetupOptions, umbra.EventHandler) (umbra.SetupReport, error) {
	return umbra.SetupReport{}, nil
}

func (f *fakeEngine) WindowsState() (umbra.WindowsState, error) { return f.winState, nil }
func (f *fakeEngine) WindowsSetup(m umbra.WindowsManifest, emit umbra.EventHandler) (umbra.WindowsReport, error) {
	f.winGot = append(f.winGot, m)
	for _, ev := range f.winEvs {
		emit(ev)
	}
	return f.winRep, f.winErr
}
func (f *fakeEngine) Cheats(umbra.CheatOptions) ([]umbra.CheatEntry, error) { return nil, nil }
func (f *fakeEngine) CheatLookup(context.Context, string, bool) (umbra.CheatEntry, error) {
	return umbra.CheatEntry{}, nil
}
func (f *fakeEngine) ListTools() ([]umbra.ToolInfo, error) { return nil, nil }
func (f *fakeEngine) MutateTools(_, _ []string, _ bool, _ umbra.EventHandler) (umbra.ToolMutationResult, error) {
	return umbra.ToolMutationResult{}, nil
}
func (f *fakeEngine) Clean(umbra.CleanOptions) (umbra.CleanResult, error) {
	return umbra.CleanResult{}, nil
}
func (f *fakeEngine) UpdateTools(context.Context, umbra.UpdateOptions, umbra.EventHandler) (umbra.UpdateToolsResult, error) {
	return umbra.UpdateToolsResult{}, nil
}

func press(code rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text}
}

func TestWizardSpanishAndQuitAbort(t *testing.T) {
	m := New(Config{Lang: i18n.ES})
	if !strings.Contains(m.View().Content, "Elige el Modo") {
		t.Fatalf("expected Spanish prompt, got:\n%s", m.View().Content)
	}
	tm, cmd := m.Update(press('q', "q"))
	m = tm.(Model)
	if !m.Aborted() || cmd == nil {
		t.Fatalf("expected q to mark Aborted and return tea.Quit")
	}
}

func TestWizardPromptPreselection(t *testing.T) {
	eng := linuxEngine(false)
	m := New(Config{Engine: eng, Lang: i18n.EN, Prompt: umbra.PromptOrbit})
	m = drive(m, m.Init()())
	if m.prompts()[m.promptIdx] != umbra.PromptOrbit {
		t.Fatalf("promptIdx = %d (%v), want orbit", m.promptIdx, m.prompts()[m.promptIdx])
	}
	m = until(t, m, ScreenPrompt)
	m = enter(m)
	if m.man.Prompt != umbra.PromptOrbit {
		t.Fatalf("man.Prompt = %v, want orbit", m.man.Prompt)
	}
}
