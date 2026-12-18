package tui

import (
	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProfileSnapshot(t *testing.T) {
	p := synthetic(t)
	pr := config.Profile{ID: "alpha", CodexHome: t.TempDir(), Effort: "medium"}
	write := func(file, s string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(pr.CodexHome, file), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("config.toml", `model="root"
profile="work"
[profiles.work]
model="demo"
model_reasoning_effort="high"`)
	auth := `{"tokens":{"access_token":"fake-secret","account_id":"workspace-A"}}`
	write("auth.json", auth)
	r := cached(pr)
	if r.auth != "Stored" || r.model != "demo" || r.effort != "high" {
		t.Fatal("file inheritance")
	}
	a, b := int64(300), int64(10080)
	r.email = "sample@example.invalid"
	r.at = time.Now().Add(-time.Minute)
	r.stale = false
	r.limits = []appserver.Quota{{Primary: &appserver.Window{Minutes: &a, Used: 12}, Secondary: &appserver.Window{Minutes: &b, Used: 90}}}
	if !storeLimits(r) {
		t.Fatal("write")
	}
	data, e := os.ReadFile(cachePath(r.key))
	if e != nil || strings.Contains(string(data), "fake-secret") || strings.Contains(string(data), "workspace-A") {
		t.Fatal("unsafe cache")
	}
	p.cfg.Profiles["alpha"] = pr
	p.reports["alpha"] = cached(pr)
	p.selectName("alpha")
	if p.reports["alpha"].email != r.email {
		t.Fatal("identity cache")
	}
	view := ansi.Strip(p.View())
	for _, v := range []string{"Cached", "88%", "10%", "Account", "5 Hours", "Weekly", "e Edit", "w New window", "Settings"} {
		if !strings.Contains(view, v) {
			t.Fatal(v, view)
		}
	}
	for _, debug := range []string{"demo", "medium", "Model", "YOLO", "MCPs", "Skills", " · TOML", " · CodXS", "Daemon", "External"} {
		if strings.Contains(view, debug) {
			t.Fatal("technical details visible", debug)
		}
	}
	p.do("editProfile")
	if strings.Contains(p.View(), "Reasoning") {
		t.Fatal("execution leaked into presentation")
	}
	p.editWorkspace()
	if details := ansi.Strip(p.View()); strings.Contains(details, "demo · TOML") || strings.Contains(details, "medium · CodXS") {
		t.Fatal("model overrides leaked into workspace editor")
	}
	if strings.Contains(view, "Usage") {
		t.Fatal("obsolete tab")
	}
	write("auth.json", strings.Replace(auth, "fake-secret", "rotated", 1))
	if cached(pr).email != "" {
		t.Fatal("stale identity")
	}
	write("auth.json", strings.Replace(auth, "workspace-A", "workspace-B", 1))
	if len(cached(pr).limits) > 0 {
		t.Fatal("account changed")
	}
	if validSnapshot([]byte(`{"Limits":[{"primary":{}}]}`)) {
		t.Fatal("missing usage")
	}
}

func TestProfileActions(t *testing.T) {
	p := synthetic(t)
	click := func(x, y int) tea.Cmd { return p.mouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft}) }
	rowOf := func(label string) int {
		t.Helper()
		for row, text := range strings.Split(ansi.Strip(p.View()), "\n") {
			if strings.Contains(text, label) {
				return row
			}
		}
		t.Fatalf("missing %q", label)
		return -1
	}
	footer := strings.Split(ansi.Strip(p.View()), "\n")[p.h-1]
	click(strings.Index(footer, "e Edit"), rowOf("e Edit"))
	if p.action != "editProfile" || !strings.HasPrefix(p.caption, "Edit Workspace") {
		t.Fatal("edit click")
	}
	p.cancelForm()
	p.palette()
	press(p, "Edit")
	p.submit()
	press(p, "Account name")
	p.submit()
	if p.action != "accountName" || p.mode != "input" {
		t.Fatal("rename account")
	}
	p.mode = ""
	click(55, rowOf("beta"))
	if p.selected() != "beta" {
		t.Fatal("bar selection")
	}
	if press(p, "R") != nil || p.reloading {
		t.Fatal("uppercase refresh")
	}
	press(p, "?")
	if click(indent+9, rowOf("Refresh all")) == nil || !p.reloading || p.working != "" {
		t.Fatal("collective refresh")
	}
}

func TestCenteredMouse(t *testing.T) {
	p := synthetic(t)
	p.Update(tea.WindowSizeMsg{Width: 168, Height: 43})
	x, y := p.origin()
	if x != (168-p.w)/2 || y != (43-p.h)/2 {
		t.Fatal(x, y)
	}
	rows := strings.Split(ansi.Strip(p.View()), "\n")
	if strings.TrimSpace(rows[y-1]) != "" || strings.Index(rows[y], "CodXS") != x+3 {
		t.Fatal("misaligned header")
	}
	click := func(col, row int) { p.Update(tea.MouseMsg{X: col, Y: row, Button: tea.MouseButtonLeft}) }
	click(1, y+9)
	if p.selected() != "alpha" {
		t.Fatal("margin selected a profile")
	}
	for row, line := range rows {
		if col := strings.Index(line, "beta"); col >= 0 {
			click(col, row)
			break
		}
	}
	if p.selected() != "beta" {
		t.Fatal("selection")
	}
	click(strings.Index(rows[y], "Settings"), y)
	if p.section != 3 {
		t.Fatal("tab")
	}
	_, y = p.origin()
	rows = strings.Split(ansi.Strip(p.View()), "\n")
	click(strings.Index(rows[y+p.h-1], "Commands"), y+p.h-1)
	if p.mode != "palette" {
		t.Fatal("footer")
	}
}

func TestFooterAfterResize(t *testing.T) {
	p := synthetic(t)
	for _, size := range []tea.WindowSizeMsg{{Width: 151, Height: 40}, {Width: 80, Height: 31}, {Width: 91, Height: 24}, {Width: 60, Height: 16}} {
		p.Update(size)
		_, y := p.origin()
		row := y + p.h - 1
		footer := strings.Split(ansi.Strip(p.View()), "\n")[row]
		col := strings.Index(footer, "Commands")
		if col < 0 {
			t.Fatal(footer)
		}
		p.Update(tea.MouseMsg{X: col, Y: row, Button: tea.MouseButtonLeft})
		if p.mode != "palette" {
			t.Fatal(size)
		}
		p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	}
}

func TestPaletteRefreshLimits(t *testing.T) {
	p := synthetic(t)
	for n, pr := range p.cfg.Profiles {
		pr.CodexHome = t.TempDir()
		p.cfg.Profiles[n] = pr
	}
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	p.call = func(name, id string, args ...string) (any, error) {
		return record{"id": id, "running": true, "healthy": true, "authenticated": true, "limits": appserver.Quota{Primary: &appserver.Window{Used: 23, Minutes: new(int64(300))}}}, nil
	}
	p.move(1)
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, item := range batch {
				run(item)
			}
			return
		}
		_, next := p.Update(msg)
		run(next)
	}
	for _, which := range []string{"shortcut", "palette"} {
		if which == "shortcut" {
			run(press(p, "r"))
		} else {
			press(p, "?")
			for _, ch := range "Refresh all" {
				if press(p, string(ch)) != nil || p.mode != "palette" {
					t.Fatal("command executed while typing")
				}
			}
			run(p.submit())
		}
		if p.selected() != "beta" || len(p.pending) > 0 {
			t.Fatal("focus lost or refresh incomplete")
		}
		for _, id := range []string{"alpha", "beta", "gamma"} {
			q := p.reports[id].limits
			if len(q) != 1 || q[0].Primary.Used != 23 {
				t.Fatal(which, id, q)
			}
		}
	}
}
