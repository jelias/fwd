package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

func die(msg string) {
	fmt.Fprintln(os.Stderr, "fwd: "+msg)
	os.Exit(1)
}

var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && strings.HasPrefix(info.Main.Version, "v") {
			version = strings.TrimPrefix(info.Main.Version, "v")
		}
		fmt.Println("fwd " + version)
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "setup" {
		if _, err := setup(); err != nil {
			die(err.Error())
		}
		return
	}
	saved, err := resolveSettings(os.Args[1:])
	if err != nil {
		die(err.Error())
	}
	exportSettings(saved)

	cfg := loadConfig()
	core, err := installCore(cfg)
	if err != nil {
		die(err.Error())
	}
	cfg.Core = core
	menu := len(os.Args) > 1 && os.Args[1] == "menu"
	if len(os.Args) > 1 && !menu {
		die(syscall.Exec(core, append([]string{core}, os.Args[1:]...), os.Environ()).Error())
	}

	pidFile := filepath.Join(cfg.State, "run.pid")
	if pid, _ := strconv.Atoi(strings.TrimSpace(readFile(pidFile))); pid > 0 && pid != os.Getpid() && pidAlive(pid) {
		die("already running (pid " + strconv.Itoa(pid) + ")")
	}
	foreground := menu && slices.Equal(os.Args[2:], []string{"--foreground"})
	if menu && !foreground && len(os.Args) > 2 {
		die("usage: fwd menu [--foreground]")
	}
	if menu && !foreground {
		if err := detachMenu(cfg, pidFile); err != nil {
			die(err.Error())
		}
		return
	}
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		die(err.Error())
	}
	release := func() { os.Remove(pidFile) }
	defer release()

	logLine(cfg, fmt.Sprintf("started: host=%s interval=%ds auto=%s", cfg.Host, int(cfg.Interval/time.Second), cfg.AutoPorts))

	if menu {
		runMenu(cfg, release)
		return
	}

	p := tea.NewProgram(newModel(cfg), tea.WithoutSignalHandler())
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		p.Send(stopMsg{})
	}()
	if _, err := p.Run(); err != nil {
		die(err.Error())
	}
}
