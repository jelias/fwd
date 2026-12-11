package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"
)

type menuBar struct {
	cfg     Config
	release func()
	trigger chan struct{}
	quit    chan struct{}
	quitOne sync.Once
	stopOne sync.Once

	coreMu  sync.Mutex // one engine command at a time, and none after stop
	stopped bool

	title string
	menu  []menuEntry
	done  chan struct{} // closed when the shown menu is replaced, to end its click listeners
}

// detachMenu starts the menu bar as its own session, so it outlives the terminal that ran `fwd menu`.
func detachMenu(cfg Config, pidFile string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	logPath := filepath.Join(cfg.State, "run.log")
	log, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(self, "menu", "--foreground")
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Claim the lock for the child now, so a second fwd started before the child writes it is refused.
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o644)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case <-exited:
		os.Remove(pidFile)
		return errors.New("the menu bar did not start, see " + logPath)
	case <-time.After(time.Second):
	}
	fmt.Printf("fwd: in the menu bar (pid %d); quit it from its menu\n", cmd.Process.Pid)
	return nil
}

func runMenu(cfg Config, release func()) {
	b := &menuBar{cfg: cfg, release: release, trigger: make(chan struct{}, 1), quit: make(chan struct{})}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		b.askQuit()
	}()
	systray.Run(b.ready, b.shutdown)
	b.shutdown()
}

func (b *menuBar) ready() {
	b.show("fwd", []menuEntry{{Title: "connecting…"}, {}, {Title: "Quit fwd", Cmd: cmdQuit}})
	for {
		b.show(b.tick())
		select {
		case <-time.After(b.cfg.Interval):
		case <-b.trigger:
		case <-b.quit:
			systray.Quit()
			return
		}
	}
}

func (b *menuBar) core(args ...string) {
	b.coreMu.Lock()
	defer b.coreMu.Unlock()
	if b.stopped {
		return
	}
	out, _ := exec.Command(b.cfg.Core, args...).CombinedOutput()
	appendLog(b.cfg, string(out))
}

func (b *menuBar) tick() (string, []menuEntry) {
	b.core("tick")
	st := readState(b.cfg, pidAlive)
	st.Groups = loadGroups(b.cfg.Groups)
	return buildMenu(b.cfg, st)
}

func (b *menuBar) askQuit() {
	b.quitOne.Do(func() { close(b.quit) })
}

func (b *menuBar) shutdown() {
	b.stopOne.Do(func() {
		b.coreMu.Lock()
		_ = exec.Command(b.cfg.Core, "stop").Run()
		b.stopped = true
		b.coreMu.Unlock()
		b.release()
	})
}

// show replaces the menu only when it changed, so an open menu is not rebuilt under the cursor on every tick.
func (b *menuBar) show(title string, menu []menuEntry) {
	if title == b.title && reflect.DeepEqual(menu, b.menu) {
		return
	}
	if b.done != nil {
		close(b.done)
	}
	b.title, b.menu, b.done = title, menu, make(chan struct{})
	systray.SetTitle(title)
	systray.ResetMenu()
	for _, e := range menu {
		b.add(nil, e)
	}
}

func (b *menuBar) add(parent *systray.MenuItem, e menuEntry) {
	if e.separator() {
		if parent == nil {
			systray.AddSeparator()
		} else {
			parent.AddSeparator()
		}
		return
	}
	var item *systray.MenuItem
	if parent == nil {
		item = systray.AddMenuItem(e.Title, "")
	} else {
		item = parent.AddSubMenuItem(e.Title, "")
	}
	for _, s := range e.Sub {
		b.add(item, s)
	}
	if !e.clickable() {
		if len(e.Sub) == 0 {
			item.Disable()
		}
		return
	}
	go func(done chan struct{}) {
		for {
			select {
			case _, ok := <-item.ClickedCh:
				if !ok {
					return
				}
				b.act(e)
			case <-done:
				return
			}
		}
	}(b.done)
}

func (b *menuBar) act(e menuEntry) {
	switch {
	case e.Cmd == cmdQuit:
		b.askQuit()
		return
	case e.Open != "":
		_ = exec.Command("open", e.Open).Run()
		return
	case e.Core != nil:
		// The menu can be a tick old: reconcile, and stop only if the same server still holds the port.
		_, menu := b.tick()
		if !slices.ContainsFunc(menu, func(m menuEntry) bool { return slices.ContainsFunc(m.Sub, e.same) }) {
			logLine(b.cfg, "not done, it changed since the menu was drawn: "+e.Title)
			break
		}
		b.core(e.Core...)
	}
	select {
	case b.trigger <- struct{}{}:
	default:
	}
}
