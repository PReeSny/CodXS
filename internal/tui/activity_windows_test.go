package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestActivityChild(t *testing.T) {
	if os.Getenv("CODXS_TEST_WAIT") == "yes" {
		time.Sleep(30 * time.Second)
	}
}

func TestSimultaneousActivity(t *testing.T) {
	p := synthetic(t)
	home, err := config.ManagerConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "sessions-live")
	start := func(name string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestActivityChild$")
		cmd.Env = append(os.Environ(), "CODXS_TEST_WAIT=yes")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
		})
		if _, err := trackProcess(dir, p.workspaceRef(name), cmd.Process.Pid, processBirth(uint32(cmd.Process.Pid))); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	a, b := start("alpha"), start("beta")
	// Simulate a stale marker after PID reuse.
	wrong := fmt.Sprintf("%d-1-%s", b.Process.Pid, p.workspaceRef("gamma"))
	if err := os.WriteFile(filepath.Join(dir, wrong), nil, 0600); err != nil {
		t.Fatal(err)
	}
	p.refreshActivity()
	if len(p.active) != 2 || strings.Count(p.View(), "Running") != 2 || strings.Contains(ansi.Strip(p.View()), "●") {
		t.Fatal(p.active)
	}
	for j, cmd := range []*exec.Cmd{a, b} {
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		cmd.Wait()
		p.refreshActivity()
		if len(p.active) != 1-j || strings.Count(p.View(), "Running") != 1-j || p.active[p.workspaceRef("alpha")] {
			t.Fatal(p.active)
		}
	}
}

func TestExpansionRestart(t *testing.T) {
	p := synthetic(t)
	for _, n := range []string{"alpha", "beta"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Pair"
		pr.CodexHome = t.TempDir()
		p.cfg.Profiles[n] = pr
	}
	pr := p.cfg.Profiles["gamma"]
	pr.CodexHome = t.TempDir()
	p.cfg.Profiles["gamma"] = pr
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	if err := recordOpening("Pair", p.workspaceRef("beta"), 2); err != nil {
		t.Fatal(err)
	}
	if err := recordOpening("Pair", p.workspaceRef("alpha"), 1); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"startup": "Settings", "mouse": "off", "time": "UTC", "paths": "show"} {
		if _, err := config.UpdateUI(k, v, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"never", "remember", "last", "always"} {
		if _, err := config.UpdateUI("expand", mode, false); err != nil {
			t.Fatal(err)
		}
		q, err := newPane(context.Background(), "", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if q.section != 0 || q.focusGroup != "" || len(q.list()) != 4 || q.selected() != "gamma" || q.cfg.DefaultProfile != "alpha" {
			t.Fatal(mode, q.list(), q.selected())
		}
		if q.settings["expand"] != mode || q.settings["startup"] != "Settings" {
			t.Fatal("legacy settings lost")
		}
		p = q
	}
	if strings.Count(ansi.Strip(p.View()), "Last used") != 1 {
		t.Fatal("no last badge")
	}
	p.move(-1)
	if p.selected() != "gamma" {
		t.Fatal("entered preview")
	}
	p.move(1)
	for _, key := range []tea.KeyType{tea.KeyLeft, tea.KeyRight} {
		p.key(tea.KeyMsg{Type: key})
	}
	if len(p.list()) != 4 || p.focusGroup != "" {
		t.Fatal("horizontal key acted")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if p.selected() != "beta" {
		t.Fatal("wrong workspace")
	}
	p.move(-1)
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if len(p.list()) != 4 || p.selected() != "" || p.cfg.LastWorkspace != p.workspaceRef("beta") {
		t.Fatal("navigation changed last")
	}
}

func TestLauncherMouseReporting(t *testing.T) {
	var out strings.Builder
	filter := launcherInput(&out)
	filter(nil, tea.WindowSizeMsg{})
	if !strings.Contains(out.String(), ansi.ResetAnyEventMouseMode+ansi.SetButtonEventMouseMode) {
		t.Fatal("all-motion reporting still active")
	}
	out.Reset()
	for _, button := range []tea.MouseButton{tea.MouseButtonLeft, tea.MouseButtonWheelDown, tea.MouseButtonWheelUp} {
		m := tea.MouseMsg{Button: button, Action: tea.MouseActionPress}
		if filter(nil, m) != m {
			t.Fatal("lost mouse input", button)
		}
	}
	for _, action := range []tea.MouseAction{tea.MouseActionMotion, tea.MouseActionRelease} {
		if filter(nil, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: action}) != nil {
			t.Fatal("unused mouse event reached renderer")
		}
	}
	filter(nil, result{action: "settings"})
	filter(nil, result{action: "detached"})
	if out.Len() != 0 {
		t.Fatal("repeated mouse negotiation")
	}
	filter(nil, result{action: "launch"})
	if !strings.Contains(out.String(), ansi.ResetAnyEventMouseMode) {
		t.Fatal("mouse mode not restored after child")
	}
}
