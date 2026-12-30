package wizard

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// The text screens: User, AI .md sources, Agents and sudo. Secrets typed here go to the
// model's SetupSecrets only, and every view masks them.

var (
	gistID   = regexp.MustCompile(`^[0-9A-Za-z]+$`)
	repoPart = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]*$`)

	sourceAgents = []string{"claude", "opencode"}
)

// buf is the input buffer the screen and field are typing into.
func (m *Model) buf() *string {
	switch m.screen {
	case ScreenUser:
		return [...]*string{&m.inputs.name, &m.inputs.pw, &m.inputs.confirm}[m.field]
	case ScreenAISources:
		return &m.inputs.src
	case ScreenAgents:
		return [...]*string{new(string), &m.inputs.email, &m.inputs.token}[m.field]
	}
	return &m.inputs.sudo
}

// edit applies a typed rune or a backspace to the current input field.
func (m Model) edit(msg tea.KeyPressMsg) Model {
	b := m.buf()
	switch k := msg.String(); {
	case k == "backspace":
		if r := []rune(*b); len(r) > 0 {
			*b = string(r[:len(r)-1])
		}
	case msg.Text != "" && !strings.ContainsAny(msg.Text, "\r\n\t"):
		*b += msg.Text
	}
	return m
}

func mask(s string) string { return strings.Repeat("*", len([]rune(s))) }

func (m Model) writeField(b *strings.Builder, st palette.Styles, active bool, label, shown string) {
	cursor := ""
	line := "  " + label + ": " + shown
	if active {
		cursor = "_"
		b.WriteString(markFocus + st.Selected.Render("➜ "+label+": "+shown+cursor) + "\n")
		return
	}
	b.WriteString(st.Normal.Render(line) + "\n")
}

func (m Model) writeMsg(b *strings.Builder, st palette.Styles) {
	if m.msg != "" {
		b.WriteString(markPin + "\n" + st.Error.Render(m.msg) + "\n")
	}
}

// ---- User ----

// firstField is the first field of the user screen the person can edit: only the password when
// the manifest names the user already.
func (m Model) firstField() int {
	if m.askPassword {
		return 1
	}
	return 0
}

// prevField goes back one field of the user screen; false on the first one. What the person
// repeated is typed again, so it never outlives the password it repeats.
func (m Model) prevField() (Model, bool) {
	if m.field <= m.firstField() {
		return m, false
	}
	m.field--
	m.inputs.confirm, m.msg = "", ""
	return m, true
}

func (m Model) updateUser(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k := msg.String(); k {
	case "shift+tab", "up":
		m, _ = m.prevField()
		return m, nil
	case "esc":
		if p, ok := m.prevField(); ok {
			return p, nil
		}
		return m.back(), nil
	case "enter", "tab", "down":
		switch m.field {
		case 0:
			if err := runtime.ValidUserName(m.inputs.name); err != nil {
				m.msg = fmt.Sprintf(m.tr.UserNameInvalid, err)
				return m, nil
			}
			m.field = 1
		case 1:
			if m.inputs.pw == "" {
				m.msg = m.tr.PasswordEmpty
				return m, nil
			}
			if runtime.ValidUserPassword(m.inputs.pw) != nil {
				m.msg = m.tr.PasswordOneLine
				return m, nil
			}
			m.field = 2
		default:
			if k != "enter" {
				return m, nil // the last field: only Enter leaves the screen
			}
			if m.inputs.confirm != m.inputs.pw {
				// Either one can hold the typo, and neither can be read: both start over.
				m.inputs.pw, m.inputs.confirm, m.field = "", "", 1
				m.msg = m.tr.PasswordMatch
				return m, nil
			}
			if m.askPassword {
				// The manifest names the user already: only the password was missing.
				m.sec.UserPassword = m.inputs.pw
				return m.enter(ScreenReview).tryStart()
			}
			m.man.User = &umbra.SetupUser{Name: m.inputs.name, Create: true}
			m.sec.UserPassword = m.inputs.pw
			m = m.next()
			return m, nil
		}
		m.msg = ""
		return m, nil
	}
	return m.edit(msg), nil
}

func (m Model) viewUser(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.UserTitle) + "\n")
	if m.width >= 60 && m.height >= 16 {
		if m.distroName != "" {
			b.WriteString(st.Muted.Render(m.distroName+" has no user yet. This one gets sudo.") + "\n\n")
		} else {
			b.WriteString("\n")
		}
		boxW := min(38, max(24, m.activeLayout().L.CW-12))
		drawField := func(idx int, label, val, hint string) {
			active := m.field == idx
			bRole := "border"
			lblSt := st.Muted
			if active {
				bRole = "accent"
				lblSt = st.Title
			}
			focus := ""
			if active {
				focus = markFocus
			}
			b.WriteString(focus + lblSt.Render(label) + "\n")
			for _, line := range st.InputBox(val, boxW, bRole, active) {
				b.WriteString(focus + line + "\n")
			}
			if hint != "" {
				b.WriteString(st.Muted.Render("  "+hint) + "\n")
			}
			b.WriteString("\n")
		}
		drawField(0, m.tr.UserName, m.inputs.name, "")
		if m.field >= 1 || m.askPassword {
			drawField(1, m.tr.UserPassword, mask(m.inputs.pw), "for sudo · never saved")
		}
		if m.field >= 2 {
			drawField(2, m.tr.UserConfirm, mask(m.inputs.confirm), "")
		}
		m.writeMsg(b, st)
		return
	}
	b.WriteString("\n")
	m.writeField(b, st, m.field == 0, m.tr.UserName, m.inputs.name)
	if m.field >= 1 {
		m.writeField(b, st, m.field == 1, m.tr.UserPassword, mask(m.inputs.pw))
	}
	if m.field >= 2 {
		m.writeField(b, st, m.field == 2, m.tr.UserConfirm, mask(m.inputs.confirm))
	}
	m.writeMsg(b, st)
	b.WriteString("\n" + st.Muted.Render(m.tr.HelpText))
}

// ---- AI .md sources ----

// validSource checks the shape of an .md source: the forms the ai and logins stages accept. The
// engine stays the authority; this only gives an early, clear message.
func validSource(s string) bool {
	switch {
	case s == "" || strings.ContainsAny(s, "\r\n\x00"):
		return false
	case strings.HasPrefix(s, "gist:"):
		return gistID.MatchString(strings.TrimPrefix(s, "gist:"))
	case strings.HasPrefix(s, "repo:"):
		p := strings.SplitN(strings.TrimPrefix(s, "repo:"), "/", 3)
		return len(p) == 3 && repoPart.MatchString(p[0]) && repoPart.MatchString(p[1]) && p[2] != ""
	case strings.Contains(s, "://"):
		u, err := url.Parse(s)
		return err == nil && u.Scheme == "https" && u.Host != ""
	}
	return true // a local path
}

func (m Model) updateSources(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m.back(), nil
	case "tab":
		m.srcAgent = (m.srcAgent + 1) % len(sourceAgents)
	case "ctrl+x":
		if n := len(m.man.AI.MDSources); n > 0 {
			m.man.AI.MDSources = append([]umbra.MDSource(nil), m.man.AI.MDSources[:n-1]...)
		}
	case "enter":
		src := strings.TrimSpace(m.inputs.src)
		if src == "" {
			return m.next(), nil
		}
		if !validSource(src) {
			m.msg = m.tr.SourcesInvalid
			return m, nil
		}
		m.man.AI.MDSources = append(append([]umbra.MDSource(nil), m.man.AI.MDSources...),
			umbra.MDSource{Source: src, Agent: sourceAgents[m.srcAgent]})
		m.inputs.src, m.msg = "", ""
	default:
		m.msg = ""
		return m.edit(msg), nil
	}
	return m, nil
}

func (m Model) viewSources(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.SourcesTitle) + "\n")
	b.WriteString(st.Muted.Render(m.tr.SourcesForms) + "\n\n")
	if len(m.man.AI.MDSources) == 0 {
		b.WriteString(st.Muted.Render(m.tr.SourcesNone) + "\n")
	}
	for _, s := range m.man.AI.MDSources {
		b.WriteString(st.Normal.Render("  "+s.Agent+"  "+s.Source) + "\n")
	}
	b.WriteString("\n")
	m.writeField(b, st, true, m.tr.SourcesAgent+" ("+sourceAgents[m.srcAgent]+")", m.inputs.src)
	m.writeMsg(b, st)
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpSources))
	}
}

// ---- Agents ----

// The choices of the Agents screen, in order.
const (
	agentsNow = iota
	agentsLater
	agentsSkip
	agentsChoices
)

func agentsChoice(a umbra.SetupAgents) int {
	switch {
	case !a.Orchestrator:
		return agentsSkip
	case a.Later:
		return agentsLater
	}
	return agentsNow
}

func (m Model) updateAgents(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.field == 0 {
		switch k {
		case "esc":
			return m.back(), nil
		case "up", "k", "down", "j":
			m.cur = moveCursor(k, m.cur, agentsChoices)
		case "space", " ", "x":
			m.cur = (m.cur + 1) % agentsChoices
		case "enter":
			m.man.Agents = umbra.SetupAgents{Orchestrator: m.cur != agentsSkip, Later: m.cur == agentsLater}
			if m.cur != agentsNow {
				m.sec.JiraEmail, m.sec.JiraToken = "", ""
				return m.next(), nil
			}
			m.field = 1
		}
		return m, nil
	}
	switch k {
	case "esc", "shift+tab", "up":
		m.field--
		return m, nil
	case "enter", "tab", "down":
		if m.field == 1 {
			m.field = 2
			return m, nil
		}
		if k != "enter" {
			return m, nil
		}
		// Both may stay empty: the credentials are optional.
		m.sec.JiraEmail, m.sec.JiraToken = strings.TrimSpace(m.inputs.email), strings.TrimSpace(m.inputs.token)
		return m.next(), nil
	}
	return m.edit(msg), nil
}

func (m Model) viewAgents(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.AgentsTitle) + "\n\n")
	if m.field > 0 {
		b.WriteString(st.Selected.Render("(●)") + st.SurfaceBg.Render(" ") + st.Normal.Render(m.tr.AgentsNow) + "\n")
		b.WriteString("\n" + st.Muted.Render(m.tr.AgentsJira) + "\n")
		email := mask(m.inputs.email)
		if m.field == 1 {
			email = m.inputs.email // shown while typed, masked once left
		}
		m.writeField(b, st, m.field == 1, m.tr.AgentsEmail, email)
		m.writeField(b, st, m.field == 2, m.tr.AgentsToken, mask(m.inputs.token))
	} else {
		for i, o := range [agentsChoices][2]string{
			{m.tr.AgentsNow, m.tr.AgentsNowDesc},
			{m.tr.AgentsLater, m.tr.AgentsLaterDesc},
			{m.tr.AgentsSkip, m.tr.AgentsSkipDesc},
		} {
			if i > 0 {
				b.WriteString("\n")
			}
			m.writeRadioOption(b, st, m.cur == i, o[0], o[1])
		}
	}
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpTicks))
	}
}

// ---- sudo ----

func (m Model) updateSudo(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m.back(), nil
	case "enter":
		if m.inputs.sudo == "" {
			m.msg = m.tr.SudoEmpty
			return m, nil
		}
		m.sec.SudoPassword = m.inputs.sudo
		m.sudoDone = true
		return m.enter(ScreenReview).tryStart()
	}
	return m.edit(msg), nil
}

func (m Model) viewSudo(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.SudoTitle) + "\n")
	b.WriteString(st.Muted.Render(m.tr.SudoDesc) + "\n\n")
	m.writeField(b, st, true, m.tr.SudoPassword, mask(m.inputs.sudo))
	m.writeMsg(b, st)
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpSudo))
	}
}
