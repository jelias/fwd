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

// Groups is the saved layout, one "name: port port…" line per group. Ports stay in a group after their
// server stops, so a server that comes back on the same port lands in the same place.
type Groups []Group

func loadGroups(path string) Groups {
	var gs Groups
	for _, l := range strings.Split(readFile(path), "\n") {
		name, ports, ok := strings.Cut(l, ":")
		if name = strings.TrimSpace(name); !ok || name == "" {
			continue
		}
		g := Group{Name: name}
		for _, p := range strings.Fields(ports) {
			if n, err := strconv.Atoi(p); err == nil && gs.index(n) < 0 && !slices.Contains(g.Ports, n) {
				g.Ports = append(g.Ports, n)
			}
		}
		gs = append(gs, g)
	}
	return gs
}

func saveGroups(path string, gs Groups) error {
	var b strings.Builder
	for _, g := range gs {
		b.WriteString(g.Name + ":")
		for _, p := range g.Ports {
			b.WriteString(" " + strconv.Itoa(p))
		}
		b.WriteString("\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// index returns the index of the group holding port, or -1.
func (gs Groups) index(port int) int {
	return slices.IndexFunc(gs, func(g Group) bool { return slices.Contains(g.Ports, port) })
}

// without returns a copy of gs with port taken out, dropping a group left empty.
func (gs Groups) without(port int) Groups {
	var out Groups
	for _, g := range gs {
		g.Ports = slices.DeleteFunc(slices.Clone(g.Ports), func(p int) bool { return p == port })
		if len(g.Ports) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// put returns a copy of gs with port in the named group, before or after anchor. Without the anchor in the
// group, port goes last; without the group, a new one is added at the end.
func (gs Groups) put(name string, port, anchor int, before bool) Groups {
	out := gs.without(port)
	gi := slices.IndexFunc(out, func(g Group) bool { return g.Name == name })
	if gi < 0 {
		return append(out, Group{Name: name, Ports: []int{port}})
	}
	at := slices.Index(out[gi].Ports, anchor)
	if at < 0 {
		at = len(out[gi].Ports)
	} else if !before {
		at++
	}
	out[gi].Ports = slices.Insert(out[gi].Ports, at, port)
	return out
}

// arrange orders a section's rows group by group, followed by the ungrouped rows in the order they came,
// and sets each row's Group.
func (gs Groups) arrange(rows []Row) []Row {
	out := make([]Row, 0, len(rows))
	for _, g := range gs {
		for _, p := range g.Ports {
			for _, r := range rows {
				if r.Local == p {
					r.Group = g.Name
					out = append(out, r)
				}
			}
		}
	}
	for _, r := range rows {
		if gs.index(r.Local) < 0 {
			out = append(out, r)
		}
	}
	return out
}

// move shifts port one row up (delta -1) or down (delta 1) among a section's arranged rows. At the edge of
// its group it joins the neighbouring group; below the last group it becomes ungrouped.
func (gs Groups) move(rows []Row, port, delta int) Groups {
	i := slices.IndexFunc(rows, func(r Row) bool { return r.Local == port })
	if i < 0 {
		return gs
	}
	group, j := rows[i].Group, i+delta
	switch {
	case j < 0 || (group == "" && (j >= len(rows) || rows[j].Group == "")):
		return gs // top of the list, or ungrouped rows, which keep the order fwd finds them in
	case j >= len(rows) || rows[j].Group == "":
		return gs.without(port) // below the last group
	case rows[j].Group == group:
		return gs.put(group, port, rows[j].Local, delta < 0) // swap with the neighbour
	}
	// Join the neighbouring group: first in it when moving down, last when moving up.
	return gs.put(rows[j].Group, port, rows[j].Local, delta > 0)
}
