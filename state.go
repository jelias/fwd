package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Config struct {
	Core       string
	Host       string
	State      string
	Bridges    string
	Groups     string
	Interval   time.Duration
	RemoteRoot string
	LocalRoot  string
	AutoPorts  string
	NotifyPort int
	Home       string
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func loadConfig() Config {
	home, _ := os.UserHomeDir()
	secs, err := strconv.Atoi(env("FWD_INTERVAL", "15"))
	if err != nil || secs < 1 {
		secs = 15
	}
	notify, err := strconv.Atoi(env("FWD_NOTIFY_PORT", "8703"))
	if err != nil {
		notify = 8703
	}
	return Config{
		NotifyPort: notify,
		Host:       env("FWD_HOST", defaultHost),
		State:      env("FWD_STATE", filepath.Join(home, ".cache", "fwd")),
		Bridges:    env("FWD_BRIDGES", filepath.Join(home, ".config", "fwd", "bridges")),
		Groups:     env("FWD_GROUPS", filepath.Join(home, ".config", "fwd", "groups")),
		Interval:   time.Duration(secs) * time.Second,
		RemoteRoot: env("FWD_REMOTE_ROOT", defaultRemoteRoot),
		LocalRoot:  env("FWD_LOCAL_ROOT", filepath.Join(home, "Developer")),
		AutoPorts:  env("FWD_AUTO_PORTS", "3000-3999 4000-4999 5000-5999 8000-8999"),
		Home:       home,
	}
}

type Forward struct {
	Kind   string
	Local  int
	Remote int
}

type Listener struct {
	Port int
	PID  int
	Name string
	CWD  string
}

type Bridge struct {
	Name string
	Port int
	Up   bool
}

type State struct {
	Tunnel     string
	Forwards   []Forward
	Remote     []Listener
	Local      []Listener
	Bridges    []Bridge
	Pages      map[int][]string // devbox port → pages its branch added, e.g. /trace-lab/c2
	LocalPages map[int][]string // the same for laptop servers, by laptop port
	Open       map[int]bool     // local ports of the servers whose pages are listed
	Groups     Groups
	Log        []string
}

func parseMap(text string) []Forward {
	var out []Forward
	for _, f := range strings.Split(text, "\n") {
		p := strings.Fields(f)
		if len(p) != 3 || (p[0] != "L" && p[0] != "R") {
			continue
		}
		l, err1 := strconv.Atoi(p[1])
		r, err2 := strconv.Atoi(p[2])
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, Forward{Kind: p[0], Local: l, Remote: r})
	}
	return out
}

func parseListeners(text string) []Listener {
	var out []Listener
	for _, l := range strings.Split(text, "\n") {
		p := strings.Fields(l)
		if len(p) < 3 {
			continue
		}
		port, err := strconv.Atoi(p[0])
		if err != nil {
			continue
		}
		pid, _ := strconv.Atoi(p[1])
		ls := Listener{Port: port, PID: pid, Name: p[2]}
		if len(p) > 3 {
			ls.CWD = strings.Join(p[3:], " ")
		}
		out = append(out, ls)
	}
	return out
}

func parseBridges(text string) []Bridge {
	var out []Bridge
	for _, l := range strings.Split(text, "\n") {
		p := strings.Fields(l)
		if len(p) < 2 || strings.HasPrefix(p[0], "#") {
			continue
		}
		port, err := strconv.Atoi(p[1])
		if err != nil {
			continue
		}
		out = append(out, Bridge{Name: p[0], Port: port})
	}
	return out
}

// parsePages reads "port /path" lines.
func parsePages(text string) map[int][]string {
	out := map[int][]string{}
	for _, l := range strings.Split(text, "\n") {
		p := strings.Fields(l)
		if len(p) != 2 || !strings.HasPrefix(p[1], "/") {
			continue
		}
		if port, err := strconv.Atoi(p[0]); err == nil {
			out[port] = append(out[port], p[1])
		}
	}
	return out
}

func parseLog(text string) []string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

func pidAlive(pid int) bool {
	return pid > 0 && syscall.Kill(pid, 0) == nil
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func readState(cfg Config, alive func(int) bool) State {
	st := State{
		Tunnel:     strings.TrimSpace(readFile(filepath.Join(cfg.State, cfg.Host+".tunnel"))),
		Forwards:   parseMap(readFile(filepath.Join(cfg.State, cfg.Host+".map"))),
		Remote:     parseListeners(readFile(filepath.Join(cfg.State, cfg.Host+".listeners"))),
		Local:      parseListeners(readFile(filepath.Join(cfg.State, "local.listeners"))),
		Bridges:    parseBridges(readFile(cfg.Bridges)),
		Pages:      parsePages(readFile(filepath.Join(cfg.State, cfg.Host+".pages"))),
		LocalPages: parsePages(readFile(filepath.Join(cfg.State, "local.pages"))),
		Log:        parseLog(readFile(filepath.Join(cfg.State, "run.log"))),
	}
	for i := range st.Bridges {
		b := &st.Bridges[i]
		pid, _ := strconv.Atoi(strings.TrimSpace(readFile(filepath.Join(cfg.State, "bridge."+b.Name+".pid"))))
		b.Up = alive(pid) || st.localUp(b.Port)
	}
	return st
}

func (st State) localUp(port int) bool {
	for _, l := range st.Local {
		if l.Port == port {
			return true
		}
	}
	return false
}

func (st State) remoteListener(port int) (Listener, bool) {
	for _, l := range st.Remote {
		if l.Port == port {
			return l, true
		}
	}
	return Listener{}, false
}

type RowKind int

const (
	RowForward RowKind = iota
	RowBridge
	RowReverse
	RowNotify
	RowLocal
	RowPage // a page under the server above it
)

type Row struct {
	Kind   RowKind
	Up     bool
	Local  int
	Remote int
	Name   string
	CWD    string
	Path   string // RowPage only
	Pages  int    // servers only: how many pages the branch added
	Open   bool   // servers only: the pages are listed under it
	Group  string
}

func (r Row) Actionable() bool {
	switch r.Kind {
	case RowForward:
		return r.Up
	case RowPage:
		return r.Up && !strings.Contains(r.Path, "[") // [id] routes need a real value to open
	}
	return r.Kind == RowReverse || r.Kind == RowLocal
}

// Server reports whether the row is a dev server, which is what can be stopped, grouped and moved.
func (r Row) Server() bool {
	return r.Kind == RowForward || r.Kind == RowLocal
}

func (r Row) Openable() bool {
	return r.Server() || r.Kind == RowPage
}

func (r Row) removeArgs() []string {
	if r.Kind == RowReverse {
		return []string{"rm", strconv.Itoa(r.Local)}
	}
	return []string{"kill", strconv.Itoa(r.Local)}
}

func (r Row) URL() string {
	return "http://localhost:" + strconv.Itoa(r.Local) + r.Path
}

// withPages counts each live server's pages and, for a server that is open, lists them under it.
func withPages(rows []Row, pages map[int][]string, open map[int]bool) []Row {
	var out []Row
	for _, r := range rows {
		if !r.Server() || !r.Up {
			out = append(out, r)
			continue
		}
		port := r.Local
		if r.Kind == RowForward {
			port = r.Remote
		}
		r.Pages, r.Open = len(pages[port]), open[r.Local]
		out = append(out, r)
		if !r.Open {
			continue
		}
		for _, p := range pages[port] {
			out = append(out, Row{Kind: RowPage, Up: true, Local: r.Local, Remote: r.Remote, Path: p, Group: r.Group})
		}
	}
	return out
}

type Section struct {
	Title string
	Rows  []Row
	Empty string
}

func sections(cfg Config, st State) []Section {
	bridgePorts := map[int]bool{}
	for _, b := range st.Bridges {
		bridgePorts[b.Port] = true
	}
	forwardLocals := map[int]bool{}

	var fwd Section
	fwd.Title = cfg.Host + " → laptop"
	for _, f := range st.Forwards {
		if f.Kind != "L" {
			continue
		}
		forwardLocals[f.Local] = true
		r := Row{Kind: RowForward, Up: st.localUp(f.Local), Local: f.Local, Remote: f.Remote, Name: "?"}
		if l, ok := st.remoteListener(f.Remote); ok {
			r.Name = l.Name
			r.CWD = strings.TrimPrefix(l.CWD, cfg.RemoteRoot+"/")
		}
		fwd.Rows = append(fwd.Rows, r)
	}
	fwd.Empty = "none   fwd <port> · auto-forwards " + cfg.RemoteRoot + " listeners in " + cfg.AutoPorts

	var rev Section
	rev.Title = "laptop → " + cfg.Host
	for _, b := range st.Bridges {
		rev.Rows = append(rev.Rows, Row{Kind: RowBridge, Up: b.Up, Local: b.Port, Remote: b.Port, Name: b.Name})
	}
	for _, f := range st.Forwards {
		if f.Kind != "R" || bridgePorts[f.Local] {
			continue
		}
		r := Row{Kind: RowReverse, Up: true, Local: f.Local, Remote: f.Remote, Name: "port"}
		if f.Local == cfg.NotifyPort {
			r.Kind, r.Name = RowNotify, "notify"
		}
		rev.Rows = append(rev.Rows, r)
	}

	var local Section
	local.Title = "laptop"
	for _, l := range st.Local {
		if !strings.HasPrefix(l.CWD, cfg.LocalRoot) || forwardLocals[l.Port] || bridgePorts[l.Port] || l.Port == cfg.NotifyPort {
			continue
		}
		local.Rows = append(local.Rows, Row{Kind: RowLocal, Up: true, Local: l.Port, Name: l.Name, CWD: tildify(l.CWD, cfg.Home)})
	}
	rev.Empty = "none"
	local.Empty = "none under " + tildify(cfg.LocalRoot, cfg.Home)

	fwd.Rows = withPages(st.Groups.arrange(fwd.Rows), st.Pages, st.Open)
	local.Rows = withPages(st.Groups.arrange(local.Rows), st.LocalPages, st.Open)
	return []Section{fwd, rev, local}
}

func tildify(path, home string) string {
	if home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}
