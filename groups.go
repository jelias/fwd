package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Group is a named, ordered set of local ports, shown together under one heading.
type Group struct {
	Name  string
	Ports []int
}

// Groups is the saved layout, one group per line in the groups file:
//
//	design lab: 3001 3002
//	stagehand viewer: 3004 3006
//
// Ports stay in a group after their server stops, so a server that comes back on the same port lands in
// the same place.
type Groups []Group

func parseGroups(text string) Groups {
	var out Groups
	for _, l := range strings.Split(text, "\n") {
		name, ports, ok := strings.Cut(l, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		g := Group{Name: name}
		for _, p := range strings.Fields(ports) {
			if n, err := strconv.Atoi(p); err == nil && !out.has(n) && !slices.Contains(g.Ports, n) {
				g.Ports = append(g.Ports, n)
			}
		}
		out = append(out, g)
	}
	return out
}

func (gs Groups) String() string {
	var b strings.Builder
	for _, g := range gs {
		b.WriteString(g.Name + ":")
		for _, p := range g.Ports {
			b.WriteString(" " + strconv.Itoa(p))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func loadGroups(path string) Groups {
	return parseGroups(readFile(path))
}

func saveGroups(path string, gs Groups) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(gs.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (gs Groups) has(port int) bool {
	g, _ := gs.find(port)
	return g >= 0
}

// find returns the group index and position of port, or -1, -1.
func (gs Groups) find(port int) (int, int) {
	for gi, g := range gs {
		if pi := slices.Index(g.Ports, port); pi >= 0 {
			return gi, pi
		}
	}
	return -1, -1
}

func (gs Groups) index(name string) int {
	return slices.IndexFunc(gs, func(g Group) bool { return g.Name == name })
}

func (gs Groups) clone() Groups {
	out := make(Groups, len(gs))
	for i, g := range gs {
		out[i] = Group{Name: g.Name, Ports: slices.Clone(g.Ports)}
	}
	return out
}

// without returns gs with port taken out of its group, dropping a group left empty.
func (gs Groups) without(port int) Groups {
	out := gs.clone()
	if gi, pi := out.find(port); gi >= 0 {
		out[gi].Ports = slices.Delete(out[gi].Ports, pi, pi+1)
		if len(out[gi].Ports) == 0 {
			out = slices.Delete(out, gi, gi+1)
		}
	}
	return out
}

// put places port in the named group (creating it at the end), next to anchor: before it when before is
// true, after it otherwise. With no anchor in the group, port goes at the end.
func (gs Groups) put(name string, port, anchor int, before bool) Groups {
	out := gs.without(port)
	gi := out.index(name)
	if gi < 0 {
		return append(out, Group{Name: name, Ports: []int{port}})
	}
	ports := out[gi].Ports
	at := len(ports)
	if i := slices.Index(ports, anchor); i >= 0 {
		at = i
		if !before {
			at++
		}
	}
	out[gi].Ports = slices.Insert(ports, at, port)
	return out
}

// rename renames a group, merging it into an existing group of the new name.
func (gs Groups) rename(from, to string) Groups {
	out := gs.clone()
	fi, ti := out.index(from), out.index(to)
	switch {
	case fi < 0 || from == to:
	case ti < 0:
		out[fi].Name = to
	default:
		out[ti].Ports = append(out[ti].Ports, out[fi].Ports...)
		out = slices.Delete(out, fi, fi+1)
	}
	return out
}

// arrange orders a section's rows group by group, in saved order, followed by the ungrouped rows in the
// order they came. It sets each row's Group.
func (gs Groups) arrange(rows []Row) []Row {
	out := make([]Row, 0, len(rows))
	used := make([]bool, len(rows))
	for _, g := range gs {
		for _, p := range g.Ports {
			for i, r := range rows {
				if !used[i] && r.Local == p {
					used[i] = true
					r.Group = g.Name
					out = append(out, r)
				}
			}
		}
	}
	for i, r := range rows {
		if !used[i] {
			r.Group = ""
			out = append(out, r)
		}
	}
	return out
}

// move shifts port one row up (delta -1) or down (delta 1) among a section's arranged rows. At the edge of
// its group it crosses into the neighbouring group shown in that section; past the last group it becomes
// ungrouped. Ungrouped rows keep the order fwd finds them in, so moving within them does nothing.
func (gs Groups) move(rows []Row, port, delta int) Groups {
	cur := -1
	var order []string // group names in display order, ungrouped ("") last
	for i, r := range rows {
		if r.Local == port && cur < 0 {
			cur = i
		}
		if len(order) == 0 || order[len(order)-1] != r.Group {
			order = append(order, r.Group)
		}
	}
	if cur < 0 {
		return gs
	}
	if order[len(order)-1] != "" {
		order = append(order, "")
	}
	group := rows[cur].Group
	if next := cur + delta; next >= 0 && next < len(rows) && rows[next].Group == group {
		if group == "" {
			return gs
		}
		// Swap with the neighbour in the same group.
		out := gs.clone()
		g := out[out.index(group)]
		a, b := slices.Index(g.Ports, port), slices.Index(g.Ports, rows[next].Local)
		g.Ports[a], g.Ports[b] = g.Ports[b], g.Ports[a]
		return out
	}
	gi := slices.Index(order, group) + delta
	if gi < 0 || gi >= len(order) {
		return gs
	}
	target := order[gi]
	if target == "" {
		return gs.without(port)
	}
	// Entering from above lands first in the group; entering from below lands last.
	var anchor int
	for _, r := range rows {
		if r.Group == target {
			anchor = r.Local
			if delta > 0 {
				break
			}
		}
	}
	return gs.put(target, port, anchor, delta > 0)
}
