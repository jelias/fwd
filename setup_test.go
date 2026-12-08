package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestSSHHosts(t *testing.T) {
	got := sshHosts("testdata/ssh/config")
	want := []string{"included", "devbox", "staging", "gpu", "quoted-box"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := sshHosts("testdata/missing"); got != nil {
		t.Fatalf("missing config should list nothing, got %v", got)
	}
}

func TestSettingsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fwd", "config")
	if got := loadSettings(path); got != (settings{}) {
		t.Fatalf("no file should read as empty, got %+v", got)
	}
	want := settings{Host: "me@box.example.com", RemoteRoot: "/home/me/code", LocalRoot: "/Users/me/my code"}
	if err := saveSettings(path, want); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(path); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	unsafe := settings{Host: "-oProxyCommand=evil", RemoteRoot: "/x'; rm -rf ~; '", LocalRoot: "relative"}
	if err := saveSettings(path, unsafe); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(path); got != (settings{}) {
		t.Fatalf("unsafe values must be ignored, got %+v", got)
	}
}

func fakeProbe() probe {
	return probe{
		checkHost: func(host string) error {
			if host == "unreachable" {
				return errors.New("Host key verification failed.\nmore")
			}
			return nil
		},
		remoteDefault: func(string) string { return "/workspace" },
		remoteDir:     func(_, dir string) bool { return dir == "/workspace" || dir == "/home/me/code" },
		localDir:      func(dir string) bool { return dir == "/Users/me/Developer" || dir == "/Users/me/src" },
	}
}

func press(code rune) tea.Msg { return tea.KeyPressMsg{Code: code} }

func typed(text string) []tea.Msg {
	msgs := []tea.Msg{tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}}
	for _, r := range text {
		msgs = append(msgs, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return append(msgs, press(tea.KeyEnter))
}

// drive feeds keys to the setup model and completes each probe it starts.
func drive(m setupModel, groups ...[]tea.Msg) setupModel {
	for _, g := range groups {
		for _, msg := range g {
			next, cmd := m.Update(msg)
			m = next.(setupModel)
			for m.busy != "" && cmd != nil {
				next, cmd = m.Update(cmd())
				m = next.(setupModel)
			}
		}
	}
	return m
}

func TestSetup(t *testing.T) {
	hosts := []string{"devbox", "staging", "unreachable"}
	enter, down, esc := []tea.Msg{press(tea.KeyEnter)}, []tea.Msg{press(tea.KeyDown)}, []tea.Msg{press(tea.KeyEscape)}
	devboxSaved := settings{"devbox", "/home/me/code", "/Users/me/src"}
	cases := []struct {
		name  string
		hosts []string
		saved settings
		keys  [][]tea.Msg
		want  settings
	}{
		{"all defaults", hosts, settings{}, [][]tea.Msg{enter, enter, enter}, settings{"devbox", "/workspace", "/Users/me/Developer"}},
		{"second host, typed directories", hosts, settings{}, [][]tea.Msg{down, enter, typed("/home/me/code/"), typed("~/src")}, settings{"staging", "/home/me/code", "/Users/me/src"}},
		{"another host", hosts, settings{}, [][]tea.Msg{down, down, down, down, enter, typed("me@box.example.com"), enter, enter}, settings{"me@box.example.com", "/workspace", "/Users/me/Developer"}},
		{"no hosts in ssh config", nil, settings{}, [][]tea.Msg{typed("box"), enter, enter}, settings{"box", "/workspace", "/Users/me/Developer"}},
		{"bad answers are asked again", hosts, settings{}, [][]tea.Msg{enter, typed("code"), typed("/nope"), typed("/x; rm -rf /"), typed("/home/me/code"), typed("src"), typed("/nope"), typed("~/src")}, settings{"devbox", "/home/me/code", "/Users/me/src"}},
		{"bad host names are asked again", hosts, settings{}, [][]tea.Msg{down, down, down, enter, typed("-oProxyCommand=evil"), typed("bad host"), typed("staging"), enter, enter}, settings{"staging", "/workspace", "/Users/me/Developer"}},
		{"unreachable host, then another", hosts, settings{}, [][]tea.Msg{down, down, enter, press2(tea.KeyUp, tea.KeyEnter), enter, enter}, settings{"staging", "/workspace", "/Users/me/Developer"}},
		{"saved values are the defaults", hosts, devboxSaved, [][]tea.Msg{enter, enter, enter}, devboxSaved},
		{"another host drops the saved remote directory", hosts, devboxSaved, [][]tea.Msg{down, enter, enter, enter}, settings{"staging", "/workspace", "/Users/me/src"}},
		{"esc goes back to the host list", hosts, settings{}, [][]tea.Msg{enter, esc, down, enter, enter, enter}, settings{"staging", "/workspace", "/Users/me/Developer"}},
	}
	for _, c := range cases {
		m := drive(newSetupModel(c.hosts, c.saved, "/Users/me", fakeProbe()), c.keys...)
		if m.step != stepDone || m.s != c.want {
			t.Errorf("%s: step=%d got %+v, want %+v\n%s", c.name, m.step, m.s, c.want, ansi.Strip(m.View().Content))
		}
	}

	m := drive(newSetupModel(hosts, settings{}, "/Users/me", fakeProbe()), down, down, enter)
	if view := ansi.Strip(m.View().Content); m.step != stepHost || !strings.Contains(view, "Host key verification failed.") || strings.Contains(view, "more") || !strings.Contains(view, "Run `ssh unreachable` once") {
		t.Errorf("failed check should stay on the host list and explain:\n%s", view)
	}

	for name, keys := range map[string][][]tea.Msg{"esc on the list": {esc}, "ctrl+c mid-way": {enter, {tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}}}} {
		if m := drive(newSetupModel(hosts, settings{}, "/Users/me", fakeProbe()), keys...); m.step != stepCancelled {
			t.Errorf("%s should cancel, step=%d", name, m.step)
		}
	}

	p := fakeProbe()
	p.localDir = func(string) bool { return false }
	m = drive(newSetupModel(hosts, settings{}, "/Users/me", p), enter, enter)
	if m.step != stepLocal || m.input.Value() != "~" {
		t.Errorf("without ~/Developer the suggestion should be home, got step=%d %q", m.step, m.input.Value())
	}
}

func press2(a, b rune) []tea.Msg { return []tea.Msg{press(a), press(b)} }

func TestExportSettings(t *testing.T) {
	t.Setenv("FWD_HOST", "")
	t.Setenv("FWD_REMOTE_ROOT", "/from/env")
	t.Setenv("FWD_LOCAL_ROOT", "")
	exportSettings(settings{Host: "mybox", RemoteRoot: "/home/me/code"})
	cfg := loadConfig()
	if cfg.Host != "mybox" || cfg.RemoteRoot != "/from/env" || !strings.HasSuffix(cfg.LocalRoot, "/Developer") {
		t.Errorf("host=%q remote=%q local=%q", cfg.Host, cfg.RemoteRoot, cfg.LocalRoot)
	}
}
