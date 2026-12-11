package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// menuEntry is one line of the menu bar menu. With no Open, Core, Cmd or Sub it is a greyed-out label,
// and with no Title either it is a separator.
type menuEntry struct {
	Title string
	Open  string   // a URL or file for open(1)
	Core  []string // engine arguments to run before reconciling again
	Cmd   string   // cmdTick or cmdQuit
	Sub   []menuEntry
}

const (
	cmdTick = "tick"
	cmdQuit = "quit"
)

func (e menuEntry) separator() bool {
	return e.Title == "" && !e.clickable() && len(e.Sub) == 0
}

func (e menuEntry) same(o menuEntry) bool {
	return e.Title == o.Title && slices.Equal(e.Core, o.Core)
}

func (e menuEntry) clickable() bool {
	return e.Open != "" || e.Core != nil || e.Cmd != ""
}

// menuTitle is the text in the menu bar: the number of live servers, or ○ while the tunnel is down.
func menuTitle(st State, secs []Section) string {
	if st.Tunnel == "" {
		return "fwd ○"
	}
	n := 0
	for _, s := range secs {
		for _, r := range s.Rows {
			if r.Server() && r.Up {
				n++
			}
		}
	}
	if n == 0 {
		return "fwd"
	}
	return "fwd " + strconv.Itoa(n)
}

func serverTitle(r Row) string {
	parts := []string{strings.TrimPrefix(r.URL(), "http://")}
	if r.Kind == RowForward && r.Remote != r.Local {
		parts[0] += " ← :" + strconv.Itoa(r.Remote)
	}
	parts = append(parts, r.Name)
	if r.CWD != "" {
		parts = append(parts, truncLeft(r.CWD, 40))
	}
	return strings.Join(parts, " · ")
}

func rowEntry(cfg Config, st State, r Row) menuEntry {
	port := ":" + strconv.Itoa(r.Local)
	switch {
	case r.Kind == RowForward && !r.Up:
		return menuEntry{Title: fmt.Sprintf("○ %s dead, was %s:%d", port, cfg.Host, r.Remote)}
	case r.Kind == RowBridge && !r.Up:
		return menuEntry{Title: fmt.Sprintf("○ %s %s down", r.Name, port)}
	case r.Kind == RowBridge:
		return menuEntry{Title: fmt.Sprintf("%s %s", r.Name, port)}
	case r.Kind == RowReverse || r.Kind == RowNotify:
		return menuEntry{Title: fmt.Sprintf("%s %s → %s:%d", r.Name, port, cfg.Host, r.Remote)}
	}
	e := menuEntry{Title: serverTitle(r), Open: r.URL()}
	pages := st.LocalPages[r.Local]
	if r.Kind == RowForward {
		pages = st.Pages[r.Remote]
	}
	if len(pages) == 0 {
		return e
	}
	sub := []menuEntry{{Title: "Open " + r.URL(), Open: r.URL()}, {}}
	for _, p := range pages {
		page := Row{Kind: RowPage, Up: true, Local: r.Local, Path: p}
		pe := menuEntry{Title: p}
		if page.Actionable() {
			pe.Open = page.URL()
		}
		sub = append(sub, pe)
	}
	return menuEntry{Title: e.Title, Sub: sub}
}

func stopEntry(cfg Config, r Row) (menuEntry, bool) {
	switch {
	case r.Kind == RowReverse:
		return menuEntry{Title: fmt.Sprintf("Remove laptop:%d → %s:%d", r.Local, cfg.Host, r.Remote), Core: r.removeArgs()}, true
	case r.Server() && r.Up:
		return menuEntry{Title: fmt.Sprintf("localhost:%d · %s", r.Local, r.Name), Core: r.removeArgs()}, true
	}
	return menuEntry{}, false
}

// buildMenu lists what the TUI lists: a click on a server opens it, a server with pages opens a submenu of
// them, and stopping sits behind its own submenu, which stands in for the TUI's y/n prompt.
func buildMenu(cfg Config, st State) (string, []menuEntry) {
	st.Open = nil
	secs := sections(cfg, st)

	tunnel := "tunnel down"
	if st.Tunnel != "" {
		tunnel = "tunnel " + st.Tunnel
	}
	menu := []menuEntry{{Title: cfg.Host + " · " + tunnel}}

	var stops []menuEntry
	for _, s := range secs {
		if len(s.Rows) == 0 {
			continue
		}
		menu = append(menu, menuEntry{}, menuEntry{Title: s.Title})
		grouped := slices.ContainsFunc(s.Rows, func(r Row) bool { return r.Group != "" })
		for i, r := range s.Rows {
			if grouped && (i == 0 || s.Rows[i-1].Group != r.Group) {
				name := r.Group
				if name == "" {
					name = ungrouped
				}
				menu = append(menu, menuEntry{Title: "  " + name})
			}
			e := rowEntry(cfg, st, r)
			if grouped {
				e.Title = "    " + e.Title
			}
			menu = append(menu, e)
			if stop, ok := stopEntry(cfg, r); ok {
				stops = append(stops, stop)
			}
		}
	}
	if len(menu) == 1 {
		menu = append(menu, menuEntry{Title: "no servers"})
	}

	menu = append(menu, menuEntry{})
	if len(stops) > 0 {
		menu = append(menu, menuEntry{Title: "Stop", Sub: stops})
	}
	menu = append(menu,
		menuEntry{Title: "Reconcile now", Cmd: cmdTick},
		menuEntry{Title: "Open log", Open: filepath.Join(cfg.State, "run.log")},
		menuEntry{},
		menuEntry{Title: "Quit fwd", Cmd: cmdQuit},
	)
	return menuTitle(st, secs), menu
}
