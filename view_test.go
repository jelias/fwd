package main

import (
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

var update = flag.Bool("update", false, "rewrite golden files")

func render(t *testing.T, th theme, cfg Config, st State, cursor, width int) string {
	t.Helper()
	now := time.Date(2026, 11, 5, 10, 51, 25, 0, time.UTC)
	lines := []string{renderHeader(th, cfg, st, "next refresh in 14s", now, width)}
	body, _ := renderBody(th, cfg, sections(cfg, st), cursor, width)
	lines = append(lines, body...)
	lines = append(lines, renderLog(th, st.Log, width)...)
	lines = append(lines, renderFooter(th, width))
	return strings.Join(lines, "\n") + "\n"
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/" + name + ".golden"
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from golden:\n%s", name, got)
	}
}

func TestRenderPlain(t *testing.T) {
	cfg, st := fixtureConfig(), fixtureState()
	checkGolden(t, "view", ansi.Strip(render(t, newTheme(false), cfg, st, 0, 100)))
}

func TestRenderNarrow(t *testing.T) {
	cfg, st := fixtureConfig(), fixtureState()
	out := ansi.Strip(render(t, newTheme(true), cfg, st, 2, 60))
	for _, l := range strings.Split(out, "\n") {
		if w := ansi.StringWidth(l); w > 60 && !strings.HasPrefix(l, " fwd") {
			t.Errorf("line wider than 60 (%d): %q", w, l)
		}
	}
	checkGolden(t, "view-narrow", out)
}

func TestRenderEmpty(t *testing.T) {
	cfg := fixtureConfig()
	cfg.State, cfg.Bridges = "testdata/missing", "testdata/missing"
	checkGolden(t, "view-empty", ansi.Strip(render(t, newTheme(false), cfg, readState(cfg, pidAlive), 0, 100)))
}

func TestCursorHighlight(t *testing.T) {
	cfg, st := fixtureConfig(), fixtureState()
	lines, acts := renderBody(newTheme(false), cfg, sections(cfg, st), 1, 100)
	if len(acts) != 3 {
		t.Fatalf("actionable lines = %v", acts)
	}
	for i, l := range acts {
		hl := strings.Contains(lines[l], "48;5;254")
		if hl != (i == 1) {
			t.Errorf("row %d highlight = %v", i, hl)
		}
		if ansi.StringWidth(lines[l]) > 100 {
			t.Errorf("row %d wider than 100", i)
		}
	}
	if ansi.StringWidth(lines[acts[1]]) != 100 {
		t.Errorf("cursor row should be padded to width, got %d", ansi.StringWidth(lines[acts[1]]))
	}
}

func TestTruncLeft(t *testing.T) {
	if got := truncLeft("abcdefgh", 5); got != "…efgh" {
		t.Errorf("got %q", got)
	}
	if got := truncLeft("abc", 5); got != "abc" {
		t.Errorf("got %q", got)
	}
}
