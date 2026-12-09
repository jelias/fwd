package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type model struct {
	cfg      Config
	th       theme
	st       State
	secs     []Section
	vp       viewport.Model
	actLines []int
	width    int
	height   int
	now      time.Time
	left     int
	cursor   int
	ticking  bool
	first    bool
	again    bool
	stopping bool
	showLog  bool

	naming bool // the footer is asking for a group name for the cursor row
	recall int  // which existing group name ↑↓ last put in the input, -1 for none
	input  textinput.Model

	confirming bool
	target     Row
	confirmYes bool
}

type (
	tickDoneMsg struct{ st State }
	secondMsg   struct{}
	stopMsg     struct{}
	stoppedMsg  struct{}
	coreDoneMsg struct{}
)

func newModel(cfg Config) model {
	vp := viewport.New()
	vp.MouseWheelEnabled = true
	input := textinput.New()
	input.Prompt = ""
	st := State{Groups: loadGroups(cfg.Groups)}
	return model{cfg: cfg, th: newTheme(true), st: st, vp: vp, input: input, now: time.Now(), ticking: true, first: true}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, runTick(m.cfg), everySecond())
}

func everySecond() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return secondMsg{} })
}

func runTick(cfg Config) tea.Cmd {
	return func() tea.Msg {
		out, _ := exec.Command(cfg.Core, "tick").CombinedOutput()
		appendLog(cfg, string(out))
		return tickDoneMsg{readState(cfg, pidAlive)}
	}
}

func runStop(cfg Config) tea.Cmd {
	return func() tea.Msg {
		_ = exec.Command(cfg.Core, "stop").Run()
		return stoppedMsg{}
	}
}

func runCore(cfg Config, args ...string) tea.Cmd {
	return func() tea.Msg {
		out, _ := exec.Command(cfg.Core, args...).CombinedOutput()
		appendLog(cfg, string(out))
		return coreDoneMsg{}
	}
}

func openURL(url string) tea.Cmd {
	return func() tea.Msg {
		_ = exec.Command("open", url).Run()
		return nil
	}
}

func appendLog(cfg Config, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(cfg.State, "run.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(strings.TrimRight(text, "\n") + "\n")
}

func logLine(cfg Config, msg string) {
	appendLog(cfg, time.Now().Format("15:04:05")+" "+msg)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		m.refresh()
	case tea.BackgroundColorMsg:
		m.th = newTheme(msg.IsDark())
		m.refresh()
	case secondMsg:
		m.now = time.Now()
		if !m.ticking && !m.stopping {
			m.left--
			if m.left <= 0 {
				return m.startTick(everySecond())
			}
		}
		return m, everySecond()
	case tickDoneMsg:
		m.ticking, m.first = false, false
		groups, open := m.st.Groups, m.st.Open
		m.st = msg.st
		m.st.Groups, m.st.Open = groups, open // the model owns the layout, so a tick in flight cannot undo a move
		m.secs = sections(m.cfg, m.st)
		m.left = int(m.cfg.Interval / time.Second)
		m.clampCursor()
		m.confirming = m.confirming && slices.Contains(m.actionable(), m.target)
		m.refresh()
		if m.stopping {
			return m, runStop(m.cfg)
		}
		if m.again {
			m.again = false
			return m.startTick(nil)
		}
	case coreDoneMsg:
		return m.tickNow()
	case stoppedMsg:
		return m, tea.Quit
	case stopMsg, tea.InterruptMsg:
		return m.stop()
	case tea.MouseWheelMsg:
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		m.followScroll()
		return m, cmd
	case tea.KeyPressMsg:
		if m.naming {
			return m.nameKey(msg)
		}
		return m.key(msg.String())
	}
	return m, nil
}

func (m model) key(k string) (tea.Model, tea.Cmd) {
	if m.stopping {
		return m, nil
	}
	if k == "ctrl+c" {
		return m.stop()
	}
	if m.confirming {
		return m.confirmKey(k)
	}
	switch k {
	case "q":
		return m.stop()
	case "r":
		return m.tickNow()
	case "j", "down":
		m.moveCursor(1)
	case "k", "up":
		m.moveCursor(-1)
	case "enter", "o":
		r, ok := m.cursorRow()
		if ok && k == "enter" && r.Pages > 0 {
			m.setPages(!r.Open)
		} else if ok && r.Openable() {
			return m, openURL(r.URL())
		}
	case "x":
		if r, ok := m.cursorRow(); ok && r.Kind != RowPage {
			m.confirming, m.target, m.confirmYes = true, r, true
		}
	case "right":
		m.setPages(true)
	case "left":
		m.setPages(false)
	case "K", "shift+up":
		m.moveRow(-1)
	case "J", "shift+down":
		m.moveRow(1)
	case "g":
		if r, ok := m.cursorRow(); ok && r.Server() {
			m.naming, m.recall = true, -1
			m.input.Reset()
			return m, m.input.Focus()
		}
	case "l":
		m.showLog = !m.showLog
		m.layout()
	case "pgup":
		m.vp.PageUp()
		m.followScroll()
	case "pgdown":
		m.vp.PageDown()
		m.followScroll()
	case "home":
		m.vp.GotoTop()
		m.followScroll()
	case "end":
		m.vp.GotoBottom()
		m.followScroll()
	}
	return m, nil
}

// cursorSection returns the cursor row and the section it is in.
func (m model) cursorSection() (Row, Section, bool) {
	i := 0
	for _, s := range m.secs {
		for _, r := range s.Rows {
			if !r.Actionable() {
				continue
			}
			if i == m.cursor {
				return r, s, true
			}
			i++
		}
	}
	return Row{}, Section{}, false
}

// setGroups saves a new layout, re-sorts the sections and keeps the cursor on row r.
func (m *model) setGroups(gs Groups, r Row) {
	m.st.Groups = gs
	if err := saveGroups(m.cfg.Groups, gs); err != nil {
		logLine(m.cfg, "groups: "+err.Error())
	}
	m.secs = sections(m.cfg, m.st)
	for i, a := range m.actionable() {
		if a.Kind == r.Kind && a.Local == r.Local {
			m.cursor = i
		}
	}
	m.moveCursor(0)
}

// setPages lists or hides the pages of the cursor's server; a page row stands for its server.
func (m *model) setPages(open bool) {
	r, ok := m.cursorRow()
	if !ok || (r.Kind != RowPage && r.Pages == 0) || m.st.Open[r.Local] == open {
		return
	}
	if m.st.Open == nil {
		m.st.Open = map[int]bool{}
	}
	m.st.Open[r.Local] = open
	m.secs = sections(m.cfg, m.st)
	for i, a := range m.actionable() {
		if a.Server() && a.Local == r.Local {
			m.cursor = i
		}
	}
	m.moveCursor(0)
}

func (m *model) moveRow(delta int) {
	r, s, ok := m.cursorSection()
	if !ok || !r.Server() {
		return
	}
	servers := slices.DeleteFunc(slices.Clone(s.Rows), func(r Row) bool { return r.Kind == RowPage })
	m.setGroups(m.st.Groups.move(servers, r.Local, delta), r)
}

// sectionGroups lists the groups shown in the cursor row's section, so names from the other machine stay out.
func (m model) sectionGroups() []string {
	_, s, _ := m.cursorSection()
	var names []string
	for _, r := range s.Rows {
		if r.Group != "" && !slices.Contains(names, r.Group) {
			names = append(names, r.Group)
		}
	}
	return names
}

func (m model) nameKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "shift+up":
		m.moveRow(-1)
		return m, nil
	case "shift+down":
		m.moveRow(1)
		return m, nil
	case "up", "down":
		if names := append(m.sectionGroups(), ungrouped); len(names) > 1 {
			step := 1
			if msg.String() == "up" {
				step = -1
			}
			if m.recall < 0 && step > 0 {
				m.recall = len(names) - 1
			}
			m.recall = (max(m.recall, 0) + step + len(names)) % len(names)
			m.input.SetValue(names[m.recall])
			m.input.CursorEnd()
		}
		return m, nil
	case "esc", "ctrl+c":
		m.naming = false
		m.input.Blur()
		if msg.String() == "ctrl+c" {
			return m.stop()
		}
		return m, nil
	case "enter":
		m.naming = false
		m.input.Blur()
		// The name ends at a colon in the groups file.
		name := strings.TrimSpace(strings.ReplaceAll(m.input.Value(), ":", " "))
		if r, ok := m.cursorRow(); ok && name == ungrouped {
			m.setGroups(m.st.Groups.without(r.Local), r)
		} else if ok && name != "" {
			m.setGroups(m.st.Groups.put(name, r.Local, 0, false), r)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m model) confirmKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "left", "right", "h", "l", "tab", "shift+tab":
		m.confirmYes = !m.confirmYes
	case "enter", "y":
		m.confirming = false
		if m.confirmYes || k == "y" {
			return m, runCore(m.cfg, m.target.removeArgs()...)
		}
	case "esc", "n", "q":
		m.confirming = false
	}
	return m, nil
}

func (m model) stop() (tea.Model, tea.Cmd) {
	m.stopping = true
	if m.ticking {
		return m, nil
	}
	return m, runStop(m.cfg)
}

func (m model) tickNow() (tea.Model, tea.Cmd) {
	if m.ticking {
		m.again = true
		return m, nil
	}
	return m.startTick(nil)
}

func (m model) startTick(extra tea.Cmd) (tea.Model, tea.Cmd) {
	m.ticking = true
	return m, tea.Batch(runTick(m.cfg), extra)
}

func (m model) actionable() []Row {
	var rows []Row
	for _, s := range m.secs {
		for _, r := range s.Rows {
			if r.Actionable() {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

func (m model) cursorRow() (Row, bool) {
	r, _, ok := m.cursorSection()
	return r, ok
}

func (m *model) clampCursor() {
	if n := len(m.actionable()); m.cursor >= n {
		m.cursor = max(n-1, 0)
	}
}

func (m *model) moveCursor(delta int) {
	n := len(m.actionable())
	if n == 0 {
		return
	}
	m.cursor = min(max(m.cursor+delta, 0), n-1)
	m.refresh()
	line := m.actLines[m.cursor]
	if line < m.vp.YOffset() {
		m.vp.SetYOffset(line)
	} else if line >= m.vp.YOffset()+m.vp.Height() {
		m.vp.SetYOffset(line - m.vp.Height() + 1)
	}
}

// followScroll moves the cursor onto a visible actionable row when the viewport scrolled it away.
func (m *model) followScroll() {
	top, bottom := m.vp.YOffset(), m.vp.YOffset()+m.vp.Height()
	visible := func(i int) bool { return m.actLines[i] >= top && m.actLines[i] < bottom }
	if len(m.actLines) == 0 || visible(m.cursor) {
		return
	}
	best := -1
	for i := range m.actLines {
		if visible(i) && (best < 0 || abs(i-m.cursor) < abs(best-m.cursor)) {
			best = i
		}
	}
	if best >= 0 {
		m.cursor = best
		m.refresh()
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (m *model) layout() {
	h := m.height - 2
	if m.showLog {
		h -= logLines + 2
	}
	m.vp.SetWidth(m.width)
	m.vp.SetHeight(max(h, 1))
}

func (m *model) refresh() {
	lines, acts := renderBody(m.th, m.cfg, m.secs, m.cursor, m.width)
	m.actLines = acts
	m.vp.SetContent(strings.Join(lines, "\n"))
}

func (m model) status() string {
	switch {
	case m.stopping:
		return "stopping…"
	case m.first:
		return "connecting…"
	case m.ticking:
		return "reconciling…"
	}
	return "next refresh in " + strconv.Itoa(m.left) + "s"
}

func (m model) View() tea.View {
	var b strings.Builder
	if m.width > 0 {
		b.WriteString(renderHeader(m.th, m.cfg, m.st, m.status(), m.now, m.width))
		b.WriteString("\n")
		b.WriteString(m.vp.View())
		b.WriteString("\n")
		if m.showLog {
			b.WriteString(strings.Join(renderLog(m.th, m.st.Log, m.width), "\n"))
			b.WriteString("\n")
		}
		if m.confirming {
			b.WriteString(ansi.Truncate(renderConfirm(m.th, m.cfg, m.target, m.confirmYes), m.width, ""))
		} else if m.naming {
			b.WriteString(" " + m.th.bold.Render("group") + " › " + m.input.View() + "   " + m.th.dim.Render("↑↓ existing   ↵ save   ⇧↑↓ move   esc cancel"))
		} else {
			b.WriteString(renderFooter(m.th, m.width))
		}
	}
	v := tea.NewView(b.String())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}
