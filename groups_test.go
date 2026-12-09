package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestGroupsFile(t *testing.T) {
	path := t.TempDir() + "/groups"
	_ = os.WriteFile(path, []byte("design lab: 3001 3002 x 3001\n\nnot a group\nviewer: 3004 3001\n"), 0o644)
	want := Groups{{"design lab", []int{3001, 3002}}, {"viewer", []int{3004}}}
	if got := loadGroups(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("load = %v", got)
	}
	path = t.TempDir() + "/new/groups" // save creates the directory
	if err := saveGroups(path, want); err != nil {
		t.Fatal(err)
	}
	if got := loadGroups(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip = %v", got)
	}
}

func rows(ports ...int) []Row {
	var out []Row
	for _, p := range ports {
		out = append(out, Row{Kind: RowForward, Up: true, Local: p})
	}
	return out
}

func TestArrange(t *testing.T) {
	got := Groups{{"a", []int{3002, 4000}}, {"b", []int{3001}}}.arrange(rows(3000, 3001, 3002, 3003))
	want := []Row{{Local: 3002, Group: "a"}, {Local: 3001, Group: "b"}, {Local: 3000}, {Local: 3003}}
	for i := range want {
		if got[i].Local != want[i].Local || got[i].Group != want[i].Group {
			t.Fatalf("arrange = %+v", got)
		}
	}
}

func TestMove(t *testing.T) {
	// a: 1 2 · b: 3 · ungrouped: 4 5. Port 9 is saved in a but not running.
	gs := Groups{{"a", []int{1, 9, 2}}, {"b", []int{3}}}
	shown := gs.arrange(rows(1, 2, 3, 4, 5))
	cases := []struct {
		port, delta int
		want        Groups
	}{
		{1, 1, Groups{{"a", []int{9, 2, 1}}, {"b", []int{3}}}},     // past its neighbour
		{2, 1, Groups{{"a", []int{1, 9}}, {"b", []int{2, 3}}}},     // into b, first
		{3, -1, Groups{{"a", []int{1, 9, 2, 3}}}},                  // into a, last; b empties
		{3, 1, Groups{{"a", []int{1, 9, 2}}}},                      // out to ungrouped
		{4, -1, Groups{{"a", []int{1, 9, 2}}, {"b", []int{3, 4}}}}, // ungrouped into b
		{1, -1, gs}, // top stays
		{4, 1, gs},  // ungrouped order is fixed
		{7, 1, gs},  // not shown
	}
	for _, c := range cases {
		if got := gs.move(shown, c.port, c.delta); !reflect.DeepEqual(got, c.want) {
			t.Errorf("move(%d, %d) = %v, want %v", c.port, c.delta, got, c.want)
		}
	}
	if got := (Groups{{"a", []int{1}}}).move(Groups{{"a", []int{1}}}.arrange(rows(1)), 1, 1); got != nil {
		t.Errorf("last group, nothing below: %v", got)
	}
	if !reflect.DeepEqual(gs, Groups{{"a", []int{1, 9, 2}}, {"b", []int{3}}}) {
		t.Errorf("move changed its receiver: %v", gs)
	}
}

func TestRenderGrouped(t *testing.T) {
	cfg, st := fixtureConfig(), fixtureState()
	st.Groups = Groups{{"design lab", []int{3002, 3001}}}
	lines, _ := renderBody(newTheme(false), cfg, sections(cfg, st), 0, 100)
	got := strings.Split(ansi.Strip(strings.Join(lines, "\n")), "\n")
	want := []string{" devbox → laptop", "  design lab", "    ○  :3002", "    ●  http://localhost:3001"}
	for i, w := range want {
		if !strings.HasPrefix(got[i+1], w) {
			t.Errorf("line %d = %q, want prefix %q", i+1, got[i+1], w)
		}
	}
}
