package main

import "testing"

func pressKeys(m model, keys ...string) (model, bool) {
	ran := false
	for _, k := range keys {
		next, cmd := m.key(k)
		m, ran = next.(model), ran || cmd != nil
	}
	return m, ran
}

func promptModel() model {
	m := newModel(fixtureConfig())
	m.ticking, m.first = false, false
	m.width, m.height = 100, 30
	m.st = fixtureState()
	m.secs = sections(m.cfg, m.st)
	m.layout()
	m.refresh()
	return m
}

func TestKillPrompt(t *testing.T) {
	m, ran := pressKeys(promptModel(), "x")
	if !m.confirming || !m.confirmYes || m.target.Local != 3001 || ran {
		t.Fatalf("after x: confirming=%v yes=%v target=%+v ran=%v", m.confirming, m.confirmYes, m.target, ran)
	}
	if m, ran = pressKeys(m, "right", "enter"); m.confirming || ran {
		t.Errorf("cancel button: confirming=%v ran=%v", m.confirming, ran)
	}
	if m, ran = pressKeys(promptModel(), "x", "esc"); m.confirming || ran {
		t.Errorf("esc: confirming=%v ran=%v", m.confirming, ran)
	}
	if m, ran = pressKeys(promptModel(), "x", "right", "left", "enter"); m.confirming || !ran {
		t.Errorf("kill button: confirming=%v ran=%v", m.confirming, ran)
	}
}

func TestPromptClosesWhenRowGoes(t *testing.T) {
	m, _ := pressKeys(promptModel(), "x")
	next, _ := m.Update(tickDoneMsg{m.st})
	if !next.(model).confirming {
		t.Error("prompt should stay open while its row is still there")
	}
	next, _ = m.Update(tickDoneMsg{State{}})
	if next.(model).confirming {
		t.Error("prompt should close when its row is gone")
	}
}

func TestRemoveArgs(t *testing.T) {
	if got := (Row{Kind: RowReverse, Local: 9000}).removeArgs(); got[0] != "rm" || got[1] != "9000" {
		t.Errorf("reverse = %v", got)
	}
	if got := (Row{Kind: RowLocal, Local: 3000}).removeArgs(); got[0] != "kill" || got[1] != "3000" {
		t.Errorf("local = %v", got)
	}
}
