package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestParseGroups(t *testing.T) {
	got := parseGroups("# comment: 1\ndesign lab: 3001 3002 x 3001\n\nnot a group\nstagehand viewer: 3004 3001 3006\nempty:\n")
	want := Groups{{"design lab", []int{3001, 3002}}, {"stagehand viewer", []int{3004, 3006}}, {"empty", nil}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if again := parseGroups(got.String()); !reflect.DeepEqual(again, want) {
		t.Fatalf("round trip: got %v", again)
	}
}

func TestSaveGroups(t *testing.T) {
	path := t.TempDir() + "/fwd/groups"
	gs := Groups{{"design lab", []int{3001, 3002}}}
	if err := saveGroups(path, gs); err != nil {
		t.Fatal(err)
	}
	if got := loadGroups(path); !reflect.DeepEqual(got, gs) {
		t.Fatalf("got %v", got)
	}
}

func rowsFor(ports ...int) []Row {
	var rows []Row
	for _, p := range ports {
		rows = append(rows, Row{Kind: RowForward, Up: true, Local: p})
	}
	return rows
}

func ports(rows []Row) (out []int) {
	for _, r := range rows {
		out = append(out, r.Local)
	}
	return out
}

func TestArrange(t *testing.T) {
	gs := Groups{{"a", []int{3002, 4000}}, {"b", []int{3001}}}
	rows := gs.arrange(rowsFor(3000, 3001, 3002, 3003))
	if got := ports(rows); !reflect.DeepEqual(got, []int{3002, 3001, 3000, 3003}) {
		t.Fatalf("order = %v", got)
	}
	if rows[0].Group != "a" || rows[1].Group != "b" || rows[2].Group != "" {
		t.Fatalf("groups = %+v", rows)
	}
}

func TestMove(t *testing.T) {
	// a: 1 2 · b: 3 · ungrouped: 4 5. Port 9 is saved in a but not running.
	gs := Groups{{"a", []int{1, 9, 2}}, {"b", []int{3}}}
	rows := gs.arrange(rowsFor(1, 2, 3, 4, 5))
	cases := []struct {
		port, delta int
		want        Groups
	}{
		{1, 1, Groups{{"a", []int{2, 9, 1}}, {"b", []int{3}}}},     // swap within a
		{2, 1, Groups{{"a", []int{1, 9}}, {"b", []int{2, 3}}}},     // into b, first
		{3, -1, Groups{{"a", []int{1, 9, 2, 3}}}},                  // into a, last; b empties
		{3, 1, Groups{{"a", []int{1, 9, 2}}}},                      // out to ungrouped
		{4, -1, Groups{{"a", []int{1, 9, 2}}, {"b", []int{3, 4}}}}, // ungrouped into b
		{1, -1, gs}, // top stays
		{4, 1, gs},  // ungrouped order is fixed
		{7, 1, gs},  // not shown
	}
	for _, c := range cases {
		if got := gs.move(rows, c.port, c.delta); !reflect.DeepEqual(got, c.want) {
			t.Errorf("move(%d, %d) = %v, want %v", c.port, c.delta, got, c.want)
		}
	}
	if !reflect.DeepEqual(gs, Groups{{"a", []int{1, 9, 2}}, {"b", []int{3}}}) {
		t.Errorf("move changed its receiver: %v", gs)
	}
}

func TestRename(t *testing.T) {
	gs := Groups{{"a", []int{1}}, {"b", []int{2}}}
	if got := gs.rename("a", "c"); !reflect.DeepEqual(got, Groups{{"c", []int{1}}, {"b", []int{2}}}) {
		t.Errorf("rename = %v", got)
	}
	if got := gs.rename("a", "b"); !reflect.DeepEqual(got, Groups{{"b", []int{2, 1}}}) {
		t.Errorf("merge = %v", got)
	}
}

func TestRenderGrouped(t *testing.T) {
	cfg := fixtureConfig()
	cfg.Groups = "testdata/groups"
	st := fixtureState()
	st.Groups = loadGroups(cfg.Groups)
	out := ansi.Strip(render(t, newTheme(false), cfg, st, 0, 100))
	checkGolden(t, "view-grouped", out)
	if !strings.Contains(out, "  design lab\n    ○  :3002") {
		t.Errorf("design lab should list :3002 first, indented")
	}
}
