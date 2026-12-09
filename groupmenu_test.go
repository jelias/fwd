package main

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestGroupNameRecall(t *testing.T) {
	cfg := fixtureConfig()
	cfg.Groups = t.TempDir() + "/groups"
	m := newModel(cfg)
	m.ticking, m.first = false, false
	m.width, m.height = 100, 30
	m.st = fixtureState()
	// actionable rows: forward :3001, then laptop :3000 and :8800
	m.st.Groups = Groups{{"box", []int{3001}}, {"a", []int{3000}}, {"b", []int{8800}}}
	m.secs = sections(m.cfg, m.st)
	m.layout()
	m.refresh()

	send := func(m model, msgs ...tea.Msg) model {
		for _, msg := range msgs {
			next, _ := m.Update(msg)
			m = next.(model)
		}
		return m
	}
	g := tea.KeyPressMsg{Code: 'g', Text: "g"}
	up, down, enter := tea.KeyPressMsg{Code: tea.KeyUp}, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyEnter}

	m = send(m, down, g) // cursor on laptop :3000
	if got := m.sectionGroups(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("laptop groups = %v", got)
	}
	for i, want := range []string{"a", "b", "-", "a"} {
		if m = send(m, down); m.input.Value() != want {
			t.Errorf("down %d = %q, want %q", i, m.input.Value(), want)
		}
	}
	if m = send(m, down); m.input.Value() != "b" {
		t.Errorf("down = %q", m.input.Value())
	}
	m = send(m, enter)
	if want := (Groups{{"box", []int{3001}}, {"b", []int{8800, 3000}}}); m.naming || !reflect.DeepEqual(m.st.Groups, want) {
		t.Errorf("save: naming=%v groups=%v", m.naming, m.st.Groups)
	}
	if m = send(m, g, up); m.input.Value() != "-" {
		t.Errorf("first up should give the last entry, got %q", m.input.Value())
	}
	m = send(m, enter)
	if want := (Groups{{"box", []int{3001}}, {"b", []int{8800}}}); !reflect.DeepEqual(m.st.Groups, want) {
		t.Errorf("ungroup: %v", m.st.Groups)
	}
}
