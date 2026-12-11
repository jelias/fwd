package main

import (
	"strings"
	"testing"
)

func menuText(entries []menuEntry, indent string) string {
	var b strings.Builder
	for _, e := range entries {
		switch {
		case e.separator():
			b.WriteString(indent + "---\n")
		case e.Open != "":
			b.WriteString(indent + e.Title + "  [open " + e.Open + "]\n")
		case e.Core != nil:
			b.WriteString(indent + e.Title + "  [fwd " + strings.Join(e.Core, " ") + "]\n")
		case e.Cmd != "":
			b.WriteString(indent + e.Title + "  [" + e.Cmd + "]\n")
		case len(e.Sub) > 0:
			b.WriteString(indent + e.Title + " ▸\n" + menuText(e.Sub, indent+"\t"))
		default:
			b.WriteString(indent + "(" + e.Title + ")\n")
		}
	}
	return b.String()
}

func TestMenu(t *testing.T) {
	cfg, st := fixtureConfig(), fixtureState()
	st.Pages = map[int][]string{3000: {"/trace-lab/c2", "/blog/[slug]"}}
	st.Groups = Groups{{Name: "design lab", Ports: []int{8800}}}
	st.Open = map[int]bool{3001: true}
	title, menu := buildMenu(cfg, st)
	checkGolden(t, "menu", title+"\n"+menuText(menu, ""))
}

func TestMenuEmpty(t *testing.T) {
	cfg := fixtureConfig()
	cfg.Bridges = "testdata/none"
	title, menu := buildMenu(cfg, State{})
	checkGolden(t, "menu-empty", title+"\n"+menuText(menu, ""))
}
