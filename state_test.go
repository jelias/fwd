package main

import (
	"reflect"
	"testing"
	"time"
)

func fixtureConfig() Config {
	return Config{
		Host:       "devbox",
		State:      "testdata/state",
		Bridges:    "testdata/bridges",
		Interval:   15 * time.Second,
		RemoteRoot: "/workspace",
		LocalRoot:  "/Users/me/Developer",
		AutoPorts:  "3000-3999 4000-4999 5000-5999 8000-8999",
		Home:       "/Users/me",
		NotifyPort: 8703,
	}
}

func fixtureState() State {
	return readState(fixtureConfig(), func(pid int) bool { return pid == 4242 })
}

func TestParseMap(t *testing.T) {
	got := parseMap("L 3001 3000\nR 8701 8701\nX 1 2\nL x 3\n\n")
	want := []Forward{{"L", 3001, 3000}, {"R", 8701, 8701}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseListeners(t *testing.T) {
	got := parseListeners("3000 123 next-server /Users/me/Developer/x\n4000 777 node\n\nbad line\n8800 4444 vite /Users/me/Developer/design lab/site\n")
	want := []Listener{
		{3000, 123, "next-server", "/Users/me/Developer/x"},
		{4000, 777, "node", ""},
		{8800, 4444, "vite", "/Users/me/Developer/design lab/site"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseBridges(t *testing.T) {
	got := readState(fixtureConfig(), func(int) bool { return false }).Bridges
	want := []Bridge{{"paper", 8701, true}, {"onui-local", 8702, false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestReadState(t *testing.T) {
	st := fixtureState()
	if st.Tunnel != "48048" {
		t.Errorf("tunnel = %q", st.Tunnel)
	}
	if len(st.Forwards) != 5 || len(st.Remote) != 3 || len(st.Local) != 7 || len(st.Log) != 5 {
		t.Errorf("counts: forwards=%d remote=%d local=%d log=%d", len(st.Forwards), len(st.Remote), len(st.Local), len(st.Log))
	}
	if !st.Bridges[0].Up || st.Bridges[1].Up {
		t.Errorf("bridges = %v", st.Bridges)
	}
	empty := readState(Config{Host: "nope", State: "testdata/missing", Bridges: "testdata/missing"}, pidAlive)
	if empty.Tunnel != "" || empty.Forwards != nil || empty.Log != nil {
		t.Errorf("missing state dir should read as empty: %+v", empty)
	}
}

func TestSections(t *testing.T) {
	secs := sections(fixtureConfig(), fixtureState())
	if len(secs) != 3 {
		t.Fatalf("sections = %d", len(secs))
	}
	fwd := secs[0].Rows
	if len(fwd) != 2 || !fwd[0].Up || fwd[0].Name != "next-server" || fwd[0].CWD != ".worktrees/feature-new-checkout-flow-for-the-storefront/frontend" {
		t.Errorf("forward rows = %+v", fwd)
	}
	if fwd[1].Up || fwd[1].Name != "?" || fwd[1].Actionable() {
		t.Errorf("dead forward = %+v", fwd[1])
	}
	rev := secs[1].Rows
	if len(rev) != 3 || rev[0].Kind != RowBridge || rev[2].Kind != RowNotify || rev[2].Local != 8703 || rev[2].Actionable() {
		t.Errorf("reverse rows = %+v", rev)
	}
	local := secs[2].Rows
	if len(local) != 2 || local[0].Local != 3000 || local[0].CWD != "~/Developer/acme-website" || local[1].Local != 8800 {
		t.Errorf("local rows = %+v", local)
	}
	if secs[0].Empty == "" || secs[2].Empty != "none under ~/Developer" {
		t.Errorf("empty text = %q / %q", secs[0].Empty, secs[2].Empty)
	}
	if fwd[0].URL() != "http://localhost:3001" {
		t.Errorf("url = %q", fwd[0].URL())
	}
}

func TestPages(t *testing.T) {
	pages := parsePages("3001 /trace-lab\n3001 /trace-lab/c2\n3003 /orgs/[slug]\nbad line\n")
	rows := withPages([]Row{
		{Kind: RowForward, Up: true, Local: 3001, Remote: 3001},
		{Kind: RowForward, Up: false, Local: 3003, Remote: 3003},
	}, pages, map[int]bool{3001: true})
	closed := withPages([]Row{{Kind: RowForward, Up: true, Local: 3001, Remote: 3001}}, pages, nil)
	if len(closed) != 1 || closed[0].Pages != 2 || closed[0].Open || !rows[0].Open {
		t.Errorf("a closed server shows only its page count: %+v", closed)
	}
	local := withPages([]Row{{Kind: RowLocal, Up: true, Local: 3003}}, pages, map[int]bool{3003: true})
	if len(local) != 2 || local[1].URL() != "http://localhost:3003/orgs/[slug]" {
		t.Errorf("laptop servers are keyed by their own port: %+v", local)
	}
	if len(rows) != 4 || rows[2].URL() != "http://localhost:3001/trace-lab/c2" {
		t.Fatalf("rows = %+v", rows)
	}
	grouped := withPages([]Row{{Kind: RowForward, Up: true, Local: 3001, Remote: 3001, Group: "lab"}}, pages, map[int]bool{3001: true})
	if grouped[1].Group != "lab" || grouped[1].Server() || !grouped[1].Openable() {
		t.Errorf("a page row stays in its server's group and is not a server: %+v", grouped[1])
	}
	if !rows[1].Actionable() || (Row{Kind: RowPage, Up: true, Path: "/orgs/[slug]"}).Actionable() {
		t.Errorf("a page is actionable unless it has an unfilled [segment]")
	}
}
