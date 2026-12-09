package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// branchRepo makes a git repo whose branch adds the given files on top of origin/main.
func branchRepo(t *testing.T, base []string, added map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	for _, f := range append([]string{"README.md"}, base...) {
		write(f, "")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	for name, text := range added {
		write(name, text)
	}
	return dir
}

func TestPageRules(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cases := []struct {
		name  string
		base  []string
		added map[string]string
		want  []string
	}{
		{"next", []string{"next.config.ts", "app/layout.tsx"}, map[string]string{
			"app/page.tsx":                             "",
			"app/(static)/prototype/custom/page.tsx":   "",
			"app/_private/page.tsx":                    "",
			"app/blog/[slug]/page.tsx":                 "",
			"app/blog/[slug]/posts.ts":                 `export const posts = [{ slug: "hello" }, { slug: 'second-post' }]`,
			"app/docs/[...path]/page.tsx":              "",
			"app/prototype/custom/components/hero.tsx": "",
			"pages/about.tsx":                          "",
			"pages/docs/index.tsx":                     "",
			"pages/api/ping.ts":                        "",
			"pages/_app.tsx":                           "",
		}, []string{"/", "/about", "/blog/hello", "/blog/second-post", "/docs", "/docs/[...path]", "/prototype/custom"}},
		{"sveltekit", []string{"svelte.config.js"}, map[string]string{
			"src/routes/+page.svelte":                     "",
			"src/routes/(marketing)/pricing/+page.svelte": "",
			"src/routes/blog/[slug]/+page.svelte":         "",
			"src/routes/blog/[slug]/+page.ts":             "",
		}, []string{"/", "/blog/[slug]", "/pricing"}},
		{"remix", []string{"app/root.tsx"}, map[string]string{
			"app/routes/_index.tsx":                   "",
			"app/routes/blog.$slug.tsx":               "",
			"app/routes/_auth.login.tsx":              "",
			"app/routes/dashboard.settings/route.tsx": "",
			"app/routes/dashboard.settings/form.tsx":  "",
		}, []string{"/", "/blog/[slug]", "/dashboard/settings", "/login"}},
		{"astro", []string{"astro.config.mjs"}, map[string]string{
			"src/pages/index.astro":     "",
			"src/pages/about.md":        "",
			"src/pages/blog/[id].astro": "",
			"src/components/Card.astro": "",
		}, []string{"/", "/about", "/blog/[id]"}},
		{"nuxt", []string{"nuxt.config.ts"}, map[string]string{
			"pages/index.vue":      "",
			"pages/users/[id].vue": "",
		}, []string{"/", "/users/[id]"}},
		{"static", nil, map[string]string{
			"index.html":             "",
			"docs/guide.html":        "",
			"public/demo/index.html": "",
			"notes.txt":              "",
		}, []string{"/", "/demo", "/docs/guide.html"}},
		{"nothing added", []string{"next.config.ts", "app/page.tsx"}, nil, nil},
	}
	home := t.TempDir()
	for _, c := range cases {
		dir := branchRepo(t, c.base, c.added)
		cmd := exec.Command("bash", "core/fwd-core", "pages", "3000:"+dir)
		cmd.Env = append(os.Environ(), "HOME="+home, "FWD_STATE="+filepath.Join(home, "state"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, out)
		}
		var got []string
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if l != "" {
				got = append(got, strings.TrimPrefix(l, "3000 "))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: pages = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTogglePages(t *testing.T) {
	m := promptModel()
	m.st.Pages = map[int][]string{3000: {"/a", "/b"}} // devbox :3000 is forwarded to laptop :3001
	m.secs = sections(m.cfg, m.st)
	m.refresh()
	if r, _ := m.cursorRow(); r.Pages != 2 || r.Open || len(m.actionable()) != 3 {
		t.Fatalf("closed: %+v, %d rows", r, len(m.actionable()))
	}
	m, ran := pressKeys(m, "enter")
	if r, _ := m.cursorRow(); ran || !r.Open || len(m.actionable()) != 5 {
		t.Fatalf("open: %+v, %d rows", r, len(m.actionable()))
	}
	ticked := fixtureState()
	ticked.Pages = m.st.Pages
	next, _ := m.Update(tickDoneMsg{ticked})
	if m = next.(model); !m.st.Open[3001] {
		t.Error("a tick should keep the server open")
	}
	m, ran = pressKeys(m, "down", "x")
	if r, _ := m.cursorRow(); r.Kind != RowPage || m.confirming || ran {
		t.Errorf("x on a page row should do nothing: %+v confirming=%v", r, m.confirming)
	}
	if _, ran = pressKeys(m, "enter"); !ran {
		t.Error("enter on a page row should open it")
	}
	m, ran = pressKeys(m, "up", "enter")
	if r, _ := m.cursorRow(); ran || r.Kind != RowForward || r.Open {
		t.Errorf("enter on an open server folds it: %+v", r)
	}
	if _, ran = pressKeys(m, "o"); !ran {
		t.Error("o should still open a server that has pages")
	}
	m, _ = pressKeys(m, "right", "right")
	if r, _ := m.cursorRow(); !r.Open || len(m.actionable()) != 5 {
		t.Errorf("right opens and stays open: %+v", r)
	}
	if m, _ = pressKeys(m, "down", "left"); len(m.actionable()) != 3 {
		t.Errorf("left on a page row closes its server: %d rows", len(m.actionable()))
	}
}
