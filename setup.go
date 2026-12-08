package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

const (
	defaultHost       = "devbox"
	defaultRemoteRoot = "/workspace"
)

// The host ends up in ssh arguments, file names and sed patterns, so no leading dash and no shell or regex characters.
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]*$`)

// The remote directory is sent to the box's shell, so nothing a shell would interpret.
var remoteDirPattern = regexp.MustCompile(`^/[A-Za-z0-9_./-]*$`)

var noSetupNeeded = map[string]bool{"-h": true, "--help": true, "line": true}

type settings struct {
	Host       string
	RemoteRoot string
	LocalRoot  string
}

func configPath(home string) string {
	return filepath.Join(home, ".config", "fwd", "config")
}

func loadSettings(path string) settings {
	var s settings
	for _, line := range strings.Split(readFile(path), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "host":
			if hostPattern.MatchString(v) {
				s.Host = v
			}
		case "remote_root":
			if remoteDirPattern.MatchString(v) {
				s.RemoteRoot = v
			}
		case "local_root":
			if filepath.IsAbs(v) {
				s.LocalRoot = v
			}
		}
	}
	return s
}

func saveSettings(path string, s settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	text := "host=" + s.Host + "\nremote_root=" + s.RemoteRoot + "\nlocal_root=" + s.LocalRoot + "\n"
	return os.WriteFile(path, []byte(text), 0o644)
}

// sshHosts lists the concrete Host aliases in an ssh config, following Include.
func sshHosts(root string) []string {
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	var out []string
	var walk func(path string, depth int)
	walk = func(path string, depth int) {
		for _, line := range strings.Split(readFile(path), "\n") {
			line = strings.TrimSpace(line)
			i := strings.IndexAny(line, " \t=")
			if i < 0 || strings.HasPrefix(line, "#") {
				continue
			}
			args := strings.Fields(strings.TrimLeft(line[i:], " \t="))
			switch strings.ToLower(line[:i]) {
			case "host":
				for _, h := range args {
					h = strings.Trim(h, `"`)
					if hostPattern.MatchString(h) && !seen[h] {
						seen[h] = true
						out = append(out, h)
					}
				}
			case "include":
				if depth >= 4 {
					continue
				}
				for _, pat := range args {
					pat = strings.Trim(pat, `"`)
					if strings.HasPrefix(pat, "~/") {
						pat = filepath.Join(home, pat[2:])
					} else if !filepath.IsAbs(pat) {
						pat = filepath.Join(filepath.Dir(root), pat)
					}
					matches, _ := filepath.Glob(pat)
					for _, m := range matches {
						walk(m, depth+1)
					}
				}
			}
		}
	}
	walk(root, 0)
	return out
}

// probe is what setup needs from the outside world; tests replace it.
type probe struct {
	checkHost     func(host string) error
	remoteDefault func(host string) string
	remoteDir     func(host, dir string) bool
	localDir      func(dir string) bool
}

func sshRun(host, command string) (string, error) {
	out, err := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", host, command).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func liveProbe() probe {
	return probe{
		checkHost: func(host string) error {
			out, err := sshRun(host, "true")
			if err != nil && out != "" {
				return errors.New(out)
			}
			return err
		},
		remoteDefault: func(host string) string {
			out, err := sshRun(host, `test -d `+defaultRemoteRoot+` && echo `+defaultRemoteRoot+` || echo "$HOME"`)
			if err != nil || !remoteDirPattern.MatchString(out) {
				return defaultRemoteRoot
			}
			return out
		},
		remoteDir: func(host, dir string) bool {
			_, err := sshRun(host, "test -d '"+dir+"'")
			return err == nil
		},
		localDir: func(dir string) bool {
			st, err := os.Stat(dir)
			return err == nil && st.IsDir()
		},
	}
}

var errNoAnswer = errors.New("setup cancelled")

func interactive() bool {
	return term.IsTerminal(os.Stdin.Fd())
}

func setup() (settings, error) {
	if !interactive() {
		return settings{}, errors.New("setup needs a terminal")
	}
	home, _ := os.UserHomeDir()
	path := configPath(home)
	hosts := sshHosts(filepath.Join(home, ".ssh", "config"))
	final, err := tea.NewProgram(newSetupModel(hosts, loadSettings(path), home, liveProbe())).Run()
	if err != nil {
		return settings{}, err
	}
	m := final.(setupModel)
	if m.step != stepDone {
		return settings{}, errNoAnswer
	}
	if err := saveSettings(path, m.s); err != nil {
		return settings{}, err
	}
	fmt.Printf(" saved to %s (change it with: fwd setup)\n\n", tildify(path, home))
	return m.s, nil
}

// resolveSettings: the saved settings, or a first-run setup when there are none. FWD_HOST skips setup.
func resolveSettings(args []string) (settings, error) {
	home, _ := os.UserHomeDir()
	s := loadSettings(configPath(home))
	if s.Host != "" || os.Getenv("FWD_HOST") != "" {
		return s, nil
	}
	if !interactive() || (len(args) > 0 && noSetupNeeded[args[0]]) {
		return s, nil
	}
	return setup()
}

// exportSettings hands the settings to the engine; a variable already in the environment wins.
func exportSettings(s settings) {
	for key, value := range map[string]string{"FWD_HOST": s.Host, "FWD_REMOTE_ROOT": s.RemoteRoot, "FWD_LOCAL_ROOT": s.LocalRoot} {
		if value != "" && os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}
