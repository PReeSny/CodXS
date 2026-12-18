package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/PReeSny/codxs/internal/config"
	"golang.org/x/sys/windows"
)

// A PID alone can refer to another process after the child exits.
func processBirth(pid uint32) int64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var start, end, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &start, &end, &kernel, &user) != nil {
		return 0
	}
	if result, err := windows.WaitForSingleObject(h, 0); err != nil || result != uint32(windows.WAIT_TIMEOUT) {
		return 0
	}
	return start.Nanoseconds()
}

func trackProcess(dir, ref string, pid int, birth int64) (func(), error) {
	if birth == 0 {
		return nil, fmt.Errorf("cannot verify session process")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, fmt.Sprintf("%d-%d-%s", pid, birth, ref))
	if err := os.WriteFile(path, nil, 0600); err != nil {
		return nil, err
	}
	return func() { os.Remove(path) }, nil
}

func liveSessions(dir string) map[string]bool {
	active := map[string]bool{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		var pid uint32
		var birth int64
		var ref string
		if e.IsDir() {
			continue
		}
		if n, _ := fmt.Sscanf(e.Name(), "%d-%d-%s", &pid, &birth, &ref); n == 3 && len(ref) == 64 && birth > 0 && processBirth(pid) == birth {
			active[ref] = true
		}
	}
	return active
}

// Codex takes over console input when it enters the interactive UI.
// A PID alone also covers startup errors and is not a readiness signal.
func interactiveConsole() (bool, bool) {
	var mode uint32
	err := windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode)
	return mode&(windows.ENABLE_LINE_INPUT|windows.ENABLE_ECHO_INPUT) == 0, err == nil
}

// Track only the interactive child started by the launcher. A terminal
// accepting a spawn request says nothing about the outcome of that child.
func ObserveSession(pr config.Profile, home string) func(int) func(bool) {
	l := readProfile(pr)
	g := pr.Group
	if g == "" {
		g = (report{localIdentity: l.localIdentity, email: l.address}).groupID()
	}
	ref := openingKey(pr.ID + "\x00" + l.workspaceID)
	alreadyRaw, console := interactiveConsole()
	return func(pid int) func(bool) {
		started := time.Now().UnixNano()
		birth := processBirth(uint32(pid))
		var stop func()
		save := func() {
			if err := recordOpening(g, ref, started); err != nil {
				fmt.Fprintln(os.Stderr, "CodXS: cannot save last workspace")
			}
		}
		// Closing a successful short-lived child is a fallback for hosts
		// where a console transition cannot be observed.
		cancel := make(chan struct{})
		confirmed := make(chan bool, 1)
		if birth != 0 && console && !alreadyRaw {
			go func() {
				ready := awaitInteractive(uint32(pid), birth, cancel)
				if ready {
					var err error
					stop, err = trackProcess(filepath.Join(home, "sessions-live"), ref, pid, birth)
					if err != nil {
						fmt.Fprintln(os.Stderr, "CodXS: session indicator unavailable")
					}
					save()
				}
				confirmed <- ready
			}()
		} else {
			confirmed <- false
		}
		return func(success bool) {
			close(cancel)
			saved := <-confirmed
			if stop != nil {
				stop()
			}
			if success && !saved {
				save()
			}
		}
	}
}

// Sample only during startup. Require two consecutive raw-mode observations
// to exclude temporary terminal probes and recheck PID reuse before saving.
func awaitInteractive(pid uint32, birth int64, cancel <-chan struct{}) bool {
	const interval = 250 * time.Millisecond
	const startupWindow = 10 * time.Second
	tick := time.NewTicker(interval)
	defer tick.Stop()
	raw := false
	for range startupWindow / interval {
		select {
		case <-cancel:
			return false
		case <-tick.C:
			interactive, ok := interactiveConsole()
			ready := ok && interactive
			if ready && raw {
				return processBirth(pid) == birth
			}
			raw = ready
		}
	}
	return false
}

func recordOpening(g, ref string, started int64) error {
	return config.Update(func(c *config.Config) error {
		if started > c.LastStarted {
			c.LastStarted, c.LastWorkspace = started, ref
		}
		if g != "" {
			key := openingKey(g)
			pref := c.AccountOpenings[key]
			if started > pref.Started {
				if c.AccountOpenings == nil {
					c.AccountOpenings = map[string]config.AccountOpening{}
				}
				pref.Started, pref.Last = started, ref
				c.AccountOpenings[key] = pref
			}
		}
		return nil
	})
}

func (p *pane) refreshActivity() {
	home, err := config.ManagerConfigDir()
	if err != nil {
		return
	}
	p.active = liveSessions(filepath.Join(home, "sessions-live"))
	path, err := config.ConfigPath()
	if err != nil {
		return
	}
	if info, err := os.Stat(path); err == nil && !info.ModTime().Equal(p.activityStamp) {
		// Registry writes use atomic replacement. Read only presentation
		// metadata so a long transaction cannot stall keyboard input.
		var cfg config.Config
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &cfg) == nil {
			p.cfg.LastWorkspace, p.cfg.LastStarted = cfg.LastWorkspace, cfg.LastStarted
			p.cfg.AccountOpenings = cfg.AccountOpenings
			p.activityStamp = info.ModTime()
		}
	}
}
