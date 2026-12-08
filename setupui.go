package main

import (
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

type setupStep int

const (
	stepHost setupStep = iota
	stepHostText
	stepRemote
	stepLocal
	stepDone
	stepCancelled
)

const otherHost = "Another host…"

type setupModel struct {
	th     theme
	hosts  []string
	saved  settings
	home   string
	p      probe
	step   setupStep
	cursor int
	input  textinput.Model
	busy   string
	errMsg string
	s      settings
}

type (
	hostCheckedMsg struct {
		host          string
		err           error
		remoteDefault string
	}
	remoteCheckedMsg struct {
		dir string
		ok  bool
	}
)

func newSetupModel(hosts []string, saved settings, home string, p probe) setupModel {
	input := textinput.New()
	input.Prompt = " › "
	m := setupModel{th: newTheme(true), hosts: hosts, saved: saved, home: home, p: p, input: input}
	for i, h := range hosts {
		if h == saved.Host {
			m.cursor = i
		}
	}
	if len(hosts) == 0 {
		m.step = stepHostText
		m.input.Focus()
	}
	return m
}

func (m setupModel) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

func (m setupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.th = newTheme(msg.IsDark())
	case tea.InterruptMsg:
		m.step = stepCancelled
		return m, tea.Quit
	case hostCheckedMsg:
		m.busy = ""
		if msg.err != nil {
			m.errMsg = "Cannot connect without a prompt: " + firstLine(msg.err.Error()) +
				"\n Run `ssh " + msg.host + "` once to accept the host key and load your key, then try again."
			return m, nil
		}
		m.s.Host = msg.host
		def := msg.remoteDefault
		if m.saved.Host == msg.host && m.saved.RemoteRoot != "" {
			def = m.saved.RemoteRoot
		}
		return m.editText(stepRemote, def)
	case remoteCheckedMsg:
		m.busy = ""
		if !msg.ok {
			m.errMsg = msg.dir + " is not a directory on " + m.s.Host
			return m, nil
		}
		m.s.RemoteRoot = msg.dir
		def := m.saved.LocalRoot
		if def == "" {
			def = filepath.Join(m.home, "Developer")
			if !m.p.localDir(def) {
				def = m.home
			}
		}
		return m.editText(stepLocal, tildify(def, m.home))
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m setupModel) editText(step setupStep, value string) (tea.Model, tea.Cmd) {
	m.step = step
	m.input.SetValue(value)
	m.input.CursorEnd()
	return m, m.input.Focus()
}

func (m setupModel) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	firstStep := m.step == stepHost || (m.step == stepHostText && len(m.hosts) == 0)
	if k == "ctrl+c" || (k == "esc" && firstStep) {
		m.step = stepCancelled
		return m, tea.Quit
	}
	if m.busy != "" {
		return m, nil
	}
	if m.step == stepHost {
		switch k {
		case "up", "k":
			m.cursor = max(m.cursor-1, 0)
		case "down", "j":
			m.cursor = min(m.cursor+1, len(m.hosts))
		case "enter":
			m.errMsg = ""
			if m.cursor == len(m.hosts) {
				return m.editText(stepHostText, "")
			}
			return m.checkHost(m.hosts[m.cursor])
		}
		return m, nil
	}
	switch k {
	case "esc":
		m.s, m.errMsg = settings{}, ""
		if len(m.hosts) == 0 {
			return m.editText(stepHostText, "")
		}
		m.step = stepHost
		return m, nil
	case "enter":
		m.errMsg = ""
		return m.submit(strings.TrimSpace(m.input.Value()))
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m setupModel) submit(value string) (tea.Model, tea.Cmd) {
	if value == "" {
		return m, nil
	}
	switch m.step {
	case stepHostText:
		if !hostPattern.MatchString(value) {
			m.errMsg = "That is not a host name. Use a name from ~/.ssh/config, or user@hostname."
			return m, nil
		}
		return m.checkHost(value)
	case stepRemote:
		dir := strings.TrimRight(value, "/")
		if dir == "" {
			dir = "/"
		}
		if !remoteDirPattern.MatchString(dir) {
			m.errMsg = "Give a full path, like /home/me/code, using only letters, digits and . _ - /"
			return m, nil
		}
		m.busy = "checking " + dir + " on " + m.s.Host + "…"
		host, p := m.s.Host, m.p
		return m, func() tea.Msg { return remoteCheckedMsg{dir, p.remoteDir(host, dir)} }
	case stepLocal:
		dir := value
		if dir == "~" || strings.HasPrefix(dir, "~/") {
			dir = filepath.Join(m.home, strings.TrimPrefix(dir, "~"))
		}
		if !filepath.IsAbs(dir) {
			m.errMsg = "Give a full path, like ~/code"
			return m, nil
		}
		if !m.p.localDir(dir) {
			m.errMsg = tildify(dir, m.home) + " is not a directory"
			return m, nil
		}
		m.s.LocalRoot = filepath.Clean(dir)
		m.step = stepDone
		return m, tea.Quit
	}
	return m, nil
}

func (m setupModel) checkHost(host string) (tea.Model, tea.Cmd) {
	m.busy = "checking " + host + "…"
	p := m.p
	return m, func() tea.Msg {
		if err := p.checkHost(host); err != nil {
			return hostCheckedMsg{host: host, err: err}
		}
		return hostCheckedMsg{host: host, remoteDefault: p.remoteDefault(host)}
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func (m setupModel) View() tea.View {
	if m.step == stepCancelled {
		return tea.NewView("")
	}
	t := m.th
	var b strings.Builder
	b.WriteString("\n " + t.bold.Render("fwd setup") + "\n\n")
	answered := func(label, value string) {
		if value != "" {
			b.WriteString(" " + t.green.Render("✓") + " " + t.dim.Render(label) + " " + value + "\n")
		}
	}
	answered("Dev box            ", m.s.Host)
	answered("Code on the box    ", m.s.RemoteRoot)
	answered("Code on this Mac   ", tildify(m.s.LocalRoot, m.home))
	if m.step == stepDone {
		return tea.NewView(b.String() + "\n")
	}
	if m.s.Host != "" {
		b.WriteString("\n")
	}

	keys := "↵ confirm   esc back"
	switch m.step {
	case stepHost:
		b.WriteString(" " + t.bold.Render("Which ssh host is your dev box?") + "\n")
		for i, h := range append(append([]string{}, m.hosts...), otherHost) {
			if i == m.cursor {
				b.WriteString(" " + t.cyan.Render("› "+h) + "\n")
			} else {
				b.WriteString("   " + h + "\n")
			}
		}
		keys = "↑↓ move   ↵ select   esc cancel"
	case stepHostText:
		b.WriteString(" " + t.bold.Render("Which ssh host is your dev box?") + "\n")
		b.WriteString(" " + t.dim.Render("A name from ~/.ssh/config, or user@hostname.") + "\n")
		b.WriteString(m.input.View() + "\n")
		if len(m.hosts) == 0 {
			keys = "↵ confirm   esc cancel"
		}
	case stepRemote:
		b.WriteString(" " + t.bold.Render("Where is your code on "+m.s.Host+"?") + "\n")
		b.WriteString(" " + t.dim.Render("Dev servers started under this directory are forwarded automatically.") + "\n")
		b.WriteString(m.input.View() + "\n")
	case stepLocal:
		b.WriteString(" " + t.bold.Render("Where is your code on this Mac?") + "\n")
		b.WriteString(" " + t.dim.Render("Dev servers started under this directory are listed too.") + "\n")
		b.WriteString(m.input.View() + "\n")
	}
	b.WriteString("\n")
	switch {
	case m.busy != "":
		b.WriteString(" " + t.yellow.Render(m.busy) + "\n")
	case m.errMsg != "":
		b.WriteString(" " + t.red.Render(m.errMsg) + "\n\n " + t.dim.Render(keys) + "\n")
	default:
		b.WriteString(" " + t.dim.Render(keys) + "\n")
	}
	return tea.NewView(b.String())
}
