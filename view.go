package main

import (
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const logLines = 8

type theme struct {
	bold, dim, cyan, yellow, red, green lipgloss.Style
	hlBg                                color.Color
}

func newTheme(dark bool) theme {
	ld := lipgloss.LightDark(dark)
	return theme{
		bold:   lipgloss.NewStyle().Bold(true),
		dim:    lipgloss.NewStyle().Faint(true),
		cyan:   lipgloss.NewStyle().Foreground(ld(lipgloss.Color("30"), lipgloss.Color("6"))),
		yellow: lipgloss.NewStyle().Foreground(ld(lipgloss.Color("130"), lipgloss.Color("3"))),
		red:    lipgloss.NewStyle().Foreground(ld(lipgloss.Color("1"), lipgloss.Color("9"))),
		green:  lipgloss.NewStyle().Foreground(ld(lipgloss.Color("28"), lipgloss.Color("2"))),
		hlBg:   ld(lipgloss.Color("254"), lipgloss.Color("237")),
	}
}

type rowStyle struct{ plain, dim, up, down lipgloss.Style }

func (t theme) row(highlight bool) rowStyle {
	base := lipgloss.NewStyle()
	if highlight {
		base = base.Background(t.hlBg)
	}
	return rowStyle{
		plain: base,
		dim:   base.Faint(true),
		up:    base.Foreground(t.green.GetForeground()),
		down:  base.Foreground(t.red.GetForeground()),
	}
}

func renderHeader(t theme, cfg Config, st State, rhs string, now time.Time, width int) string {
	tunnel := t.red.Render("down")
	if st.Tunnel != "" {
		tunnel = st.Tunnel
	}
	lhs := " " + t.bold.Render("fwd") + " " + t.cyan.Render(cfg.Host) +
		"   tunnel " + tunnel +
		"   tick " + strconv.Itoa(int(cfg.Interval/time.Second)) + "s   " +
		t.dim.Render(now.Format("15:04:05"))
	right := t.yellow.Render(rhs) + " "
	pad := width - lipgloss.Width(lhs) - lipgloss.Width(right)
	if pad < 1 {
		pad = 1
	}
	return lhs + strings.Repeat(" ", pad) + right
}

func renderFooter(t theme, width int) string {
	keys := [][2]string{{"q", "quit"}, {"r", "tick now"}, {"↵", "open"}, {"x", "stop"}, {"g", "group"}, {"l", "log"}, {"↑↓", "scroll"}}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = t.bold.Render(k[0]) + " " + k[1]
	}
	return ansi.Truncate(" "+strings.Join(parts, "   "), width, "")
}

// ungrouped is the heading over rows in no group, and the name that takes a row out of its group.
const ungrouped = "-"

func (t theme) button(label string, selected bool) string {
	if selected {
		return t.bold.Reverse(true).Render(" " + label + " ")
	}
	return t.dim.Render(" " + label + " ")
}

func renderConfirm(t theme, cfg Config, r Row, yes bool) string {
	var question, action string
	switch r.Kind {
	case RowReverse:
		question, action = fmt.Sprintf("remove laptop:%d → %s:%d?", r.Local, cfg.Host, r.Remote), "remove"
	case RowForward:
		question, action = fmt.Sprintf("stop %s:%d (%s)?", cfg.Host, r.Remote, r.Name), "stop"
	default:
		question, action = fmt.Sprintf("stop :%d (%s)?", r.Local, r.Name), "stop"
	}
	return " " + t.bold.Render(question) + "  " + t.button(action, yes) + " " + t.button("cancel", !yes) +
		"   " + t.dim.Render("←→ choose   ↵ confirm   esc cancel")
}

// renderBody returns the body lines and, for each actionable row, its line index.
func renderBody(t theme, cfg Config, secs []Section, cursor, width int) ([]string, []int) {
	var lines []string
	var actionable []int
	for _, s := range secs {
		lines = append(lines, "", " "+t.bold.Render(s.Title))
		if len(s.Rows) == 0 {
			lines = append(lines, "  "+t.dim.Render(s.Empty))
			continue
		}
		grouped := slices.ContainsFunc(s.Rows, func(r Row) bool { return r.Group != "" })
		for i, r := range s.Rows {
			if grouped && (i == 0 || s.Rows[i-1].Group != r.Group) {
				if r.Group == "" {
					lines = append(lines, "  "+t.dim.Render(ungrouped))
				} else {
					lines = append(lines, "  "+t.cyan.Render(r.Group))
				}
			}
			highlight := false
			if r.Actionable() {
				highlight = len(actionable) == cursor
				actionable = append(actionable, len(lines))
			}
			if grouped {
				rs := t.row(highlight)
				lines = append(lines, rs.plain.Render("  ")+renderRow(rs, cfg, r, width-2, highlight))
			} else {
				lines = append(lines, renderRow(t.row(highlight), cfg, r, width, highlight))
			}
		}
	}
	return lines, actionable
}

func renderRow(rs rowStyle, cfg Config, r Row, width int, highlight bool) string {
	cwdWidth := width - 58
	if cwdWidth < 20 {
		cwdWidth = 20
	}
	dot := "  ●  "
	if r.Pages > 0 && r.Open {
		dot = "  ▼  "
	} else if r.Pages > 0 {
		dot = "  ▶  "
	}
	var line string
	switch {
	case r.Kind == RowForward && r.Up:
		line = rs.up.Render(dot) + rs.plain.Render(fmt.Sprintf("%-24s ", r.URL())) +
			rs.dim.Render(fmt.Sprintf("← :%-6d", r.Remote)) +
			rs.plain.Render(fmt.Sprintf(" %-12s ", r.Name)) + rs.dim.Render(truncLeft(r.CWD, cwdWidth))
	case r.Kind == RowForward:
		line = rs.down.Render("  ○  ") + rs.plain.Render(fmt.Sprintf("%-24s ", ":"+strconv.Itoa(r.Local))) +
			rs.dim.Render(fmt.Sprintf("dead, was %s:%d", cfg.Host, r.Remote))
	case r.Kind == RowBridge && r.Up:
		line = rs.up.Render("  ●  ") + rs.plain.Render(fmt.Sprintf("%-12s %-11s ", r.Name, ":"+strconv.Itoa(r.Local))) +
			rs.dim.Render(fmt.Sprintf("http://localhost:%d/mcp on %s", r.Local, cfg.Host))
	case r.Kind == RowBridge:
		line = rs.down.Render("  ○  ") + rs.plain.Render(fmt.Sprintf("%-12s %-11s ", r.Name, ":"+strconv.Itoa(r.Local))) +
			rs.dim.Render("down · fwd bridge up "+r.Name)
	case r.Kind == RowReverse || r.Kind == RowNotify:
		line = rs.up.Render("  ●  ") + rs.plain.Render(fmt.Sprintf("%-12s %-11s ", r.Name, ":"+strconv.Itoa(r.Local))) +
			rs.dim.Render(fmt.Sprintf("%s:localhost:%d", cfg.Host, r.Remote))
	case r.Kind == RowPage:
		// A terminal hyperlink, so ⌘-hover underlines the path and ⌘-click opens the full URL.
		line = rs.dim.Render("     └ ") + rs.plain.Hyperlink(r.URL()).Render(r.Path)
	case r.Kind == RowLocal:
		line = rs.up.Render(dot) + rs.plain.Render(fmt.Sprintf("%-24s %-12s ", r.URL(), r.Name)) +
			rs.dim.Render(truncLeft(r.CWD, cwdWidth))
	}
	line = ansi.Truncate(line, width, "")
	if pad := width - lipgloss.Width(line); highlight && pad > 0 {
		line += rs.plain.Render(strings.Repeat(" ", pad))
	}
	return line
}

func truncLeft(s string, width int) string {
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	return "…" + string(runes[len(runes)-width+1:])
}

var logStamp = regexp.MustCompile(`^\d\d:\d\d:\d\d `)

func renderLog(t theme, entries []string, width int) []string {
	lines := []string{"", " " + t.bold.Render("log")}
	if len(entries) > logLines {
		entries = entries[len(entries)-logLines:]
	}
	for i := len(entries); i < logLines; i++ {
		lines = append(lines, "")
	}
	for _, e := range entries {
		line := "  " + e
		if logStamp.MatchString(e) {
			line = "  " + t.dim.Render(e[:8]) + e[8:]
		}
		lines = append(lines, ansi.Truncate(line, width, ""))
	}
	return lines
}
