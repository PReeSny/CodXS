package tui

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestLauncherFocusAndReturn(t *testing.T) {
	p := synthetic(t)
	for _, n := range []string{"beta", "gamma"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Studio"
		p.cfg.Profiles[n] = pr
	}
	p.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	p.move(1)
	if p.focusGroup != "" || len(p.list()) != 4 {
		t.Fatal("expansion took focus")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if p.selected() != "beta" || p.focusGroup != "Studio" {
		t.Fatal("workspace focus")
	}
	for _, k := range []string{"k", "2", "i", "/", "h", "l"} {
		press(p, k)
	}
	p.key(tea.KeyMsg{Type: tea.KeyTab})
	if p.mode != "" || p.section != 0 || p.selected() != "beta" {
		t.Fatal("focus escaped")
	}
	press(p, "a")
	if p.action != "addMenu" {
		t.Fatal("cannot add from workspace")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	p.move(100)
	for y, line := range strings.Split(ansi.Strip(p.View()), "\n") {
		if strings.Contains(line, "alpha") || strings.Contains(line, "Settings") {
			p.Update(tea.MouseMsg{X: 58, Y: y, Button: tea.MouseButtonLeft})
		}
	}
	if p.selected() != "gamma" || p.mode != "" || p.section != 0 {
		t.Fatal("mouse escaped")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.row != 1 || p.focusGroup != "" || p.groupAtCursor() != "Studio" {
		t.Fatal("parent focus")
	}
	press(p, " ")
	if p.focusGroup != "Studio" || p.selected() != "beta" {
		t.Fatal("space must enter group")
	}
	p.move(-2)
	if p.selected() != "beta" {
		t.Fatal("escaped focus")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	p.move(-1)
	p.key(tea.KeyMsg{Type: tea.KeyTab})
	if p.section != 3 {
		t.Fatal("settings")
	}
	p.key(tea.KeyMsg{Type: tea.KeyTab})
	if p.selected() != "alpha" {
		t.Fatal("accounts return")
	}
	p.do("addMenu")
	if p.action != "addMenu" || len(p.choices) != 3 || p.choices[2].value != "rediscover" || p.choices[1].value != "import" {
		t.Fatal("add account")
	}
}

func TestLegacyTerminalPreferences(t *testing.T) {
	synthetic(t)
	path, err := config.UIPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, legacy := range []string{"right", "down"} {
		if err := os.WriteFile(path, []byte(`{"session":"`+legacy+`","refresh":"120"}`), 0600); err != nil {
			t.Fatal(err)
		}
		if s, err := config.LoadUI(); err != nil || s["session"] != "window" || s["refresh"] != "120" {
			t.Fatal(s, err)
		}
		if s, err := config.UpdateUI("session", legacy, false); err != nil || s["session"] != "window" {
			t.Fatal(s, err)
		}
		for _, host := range []string{"wt", "wezterm"} {
			if terminalArgs(host, legacy, "dir", "codxs", "stable") != nil {
				t.Fatal(host, legacy)
			}
		}
	}
}

func TestTerminalModesAndFallback(t *testing.T) {
	p := synthetic(t)
	for _, mode := range []string{"replace", "tab", "window"} {
		if err := p.settings.Set("session", mode); err != nil {
			t.Fatal(err)
		}
		if _, err := config.UpdateUI("session", mode, false); err != nil {
			t.Fatal(err)
		}
		if saved, err := config.LoadUI(); err != nil || saved["session"] != mode {
			t.Fatal(mode, err)
		}
		for _, host := range []string{"wt", "wezterm"} {
			args := terminalArgs(host, mode, "work dir", "codxs path", "stable")
			if mode == "replace" {
				if args != nil {
					t.Fatal(args)
				}
				continue
			}
			if len(args) < 5 || !slices.Equal(args[len(args)-4:], []string{"codxs path", "open", "--id", "stable"}) || !slices.Contains(args, "work dir") {
				t.Fatal(args)
			}
			if mode == "window" && ((host == "wt" && !slices.Equal(args[:3], []string{"-w", "new", "new-tab"})) || (host == "wezterm" && !slices.Equal(args[:3], []string{"cli", "spawn", "--new-window"}))) {
				t.Fatal(args)
			}
		}
	}
	if terminalArgs("wt", "tab", "dir;new-tab", "codxs", "stable") != nil || p.settings.Set("session", "bad") == nil {
		t.Fatal("invalid input")
	}
	t.Setenv("WT_SESSION", "")
	t.Setenv("WEZTERM_PANE", "")
	p.settings["session"] = "replace"
	for _, key := range []tea.KeyType{tea.KeyCtrlT, tea.KeyCtrlJ} {
		if p.key(tea.KeyMsg{Type: key}) != nil || p.nextSession != "" || p.mode != "" {
			t.Fatal(key)
		}
	}
	cmd := press(p, "w")
	if cmd == nil {
		t.Fatal("missing new window")
	}
	p.Update(cmd())
	if p.action != "fallback" || p.working != "" || p.choice != 0 || p.settings["session"] != "replace" {
		t.Fatal("unsafe fallback")
	}
	if p.submit() != nil || p.mode != "" {
		t.Fatal("unexpected retry")
	}
}

func TestFirstVisibleAccount(t *testing.T) {
	p := synthetic(t)
	for name, pr := range p.cfg.Profiles {
		pr.CodexHome = t.TempDir()
		p.cfg.Profiles[name] = pr
	}
	p.cfg.DefaultProfile = "gamma"
	p.cfg.LastWorkspace = p.workspaceRef("beta")
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	p, err := newPane(p.ctx, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.selected() != "alpha" || !slices.Equal(p.list(), []string{"alpha", "beta", "gamma"}) {
		t.Fatal(p.selected(), p.list())
	}
	p.active = map[string]bool{p.workspaceRef("gamma"): true}
	view := ansi.Strip(p.View())
	for _, badge := range []string{"Last used", "Running", "★"} {
		if !strings.Contains(view, badge) {
			t.Fatal(badge, view)
		}
	}
	p.move(1)
	p.Update(report{id: "beta", email: "z@example.invalid"})
	p.switchTo(3)
	p.switchTo(0)
	if p.selected() != "beta" {
		t.Fatal(p.selected())
	}
}

func TestNewWindowShortcut(t *testing.T) {
	p := synthetic(t)
	t.Setenv("WT_SESSION", "")
	t.Setenv("WEZTERM_PANE", "")
	for name, pr := range p.cfg.Profiles {
		pr.CodexHome = t.TempDir()
		if name != "alpha" {
			pr.Group = "Studio"
		}
		p.cfg.Profiles[name] = pr
		p.reports[pr.ID] = cached(pr)
	}
	check := func(cmd tea.Cmd, want string) {
		t.Helper()
		if cmd == nil {
			t.Fatal("missing command")
		}
		r, ok := cmd().(result)
		if !ok || r.action != "detached" || r.name != want || r.err != errTerminal || p.nextSession != "" {
			t.Fatal(r)
		}
		// Simulate terminal acceptance without starting Codex.
		r.err = nil
		if _, cmd := p.Update(r); cmd != nil || p.working != "" || p.selected() != want {
			t.Fatal("detached launch changed focus")
		}
	}
	p.cfg.DefaultProfile = "beta"
	footer := func(workspace bool) {
		t.Helper()
		want := "a Add account   e Edit   ? Commands"
		if workspace {
			want = "a Add account   e Edit   f Default   w New window   x Remove   ? Commands"
		}
		if line := footerText(p.footerActions()); line != want {
			t.Fatal(line)
		}
	}
	palette := func() tea.Cmd {
		p.palette()
		press(p, "Open in new window")
		return p.submit()
	}
	footer(true)
	check(press(p, "w"), "alpha")
	check(palette(), "alpha")
	p.move(1)
	footer(false)
	for _, key := range []string{"w", "W"} {
		if press(p, key) != nil || p.focusGroup != "" || p.groupAtCursor() != "Studio" || p.nextSession != "" || p.working != "" {
			t.Fatal("group shortcut changed state")
		}
	}
	if palette() != nil || len(p.menu()) != 0 || p.mode != "palette" {
		t.Fatal("group offered a window")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.do("window") != nil || p.nextSession != "" || p.focusGroup != "" {
		t.Fatal("unavailable action entered a group")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	p.move(1)
	footer(true)
	check(press(p, "W"), "gamma")
	check(palette(), "gamma")
	if p.key(tea.KeyMsg{Type: tea.KeyCtrlJ}) != nil || p.working != "" || p.selected() != "gamma" {
		t.Fatal("unexpected launch in focused group")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	footer(false)
	p.settings["keys"] = "w W h l / r q"
	if press(p, "W") != nil || p.focusGroup != "" {
		t.Fatal("legacy binding changed group focus")
	}
}

func TestNewWindowWezTermCLI(t *testing.T) {
	t.Setenv("WT_SESSION", "")
	t.Setenv("WEZTERM_PANE", "1")
	t.Setenv("WEZTERM_UNIX_SOCKET", "demo")
	const cli = "C:/demo/wezterm.exe"
	t.Setenv("WEZTERM_EXECUTABLE", cli)
	if host, bin := nativeTerminal("window", "C:/demo/wezterm-gui.exe"); host != "wezterm" || bin != cli {
		t.Fatal(host, bin)
	}
	t.Setenv("WEZTERM_EXECUTABLE", "wezterm.exe")
	if host, _ := nativeTerminal("window", "C:/demo/wezterm-gui.exe"); host != "" {
		t.Fatal("accepted relative path")
	}
}

func TestCatalogCommandShortcuts(t *testing.T) {
	for _, section := range []int{1, 2} {
		p := synthetic(t)
		p.section, p.skills = section, section == 2
		p.catalog.names = []string{"item"}
		p.palette()
		var keys []string
		for _, o := range p.menu() {
			keys = append(keys, o.key)
		}
		if strings.Join(keys, " ") != "a e x f3 s f4 f5 f6 r /" {
			t.Fatal(keys)
		}
		p.key(tea.KeyMsg{Type: tea.KeyEsc})
		if press(p, "r") == nil || !p.pending["catalog"] || p.reloading {
			t.Fatal("catalog refresh")
		}
	}
}

func TestCommandsContextAndTyping(t *testing.T) {
	p := synthetic(t)
	esc := func() { p.key(tea.KeyMsg{Type: tea.KeyEsc}) }
	check := func(want string) {
		t.Helper()
		before, field, focus, group := p.cursorItem(), p.field, p.focused, p.focusGroup
		press(p, "?")
		if p.mode != "palette" || p.menuFooter() != "" {
			t.Fatal(p.mode, p.menuFooter())
		}
		var got []string
		keys := map[string]bool{}
		for _, o := range p.menu() {
			if o.key == "" || keys[o.key] || (o.value == "all" && o.key != "r") {
				t.Fatal("invalid shortcut", o)
			}
			keys[o.key] = true
			got = append(got, o.value)
		}
		if strings.Join(got, " ") != want {
			t.Fatal(got)
		}
		p.move(1)
		esc()
		if p.mode != "" || p.cursorItem() != before || p.field != field || p.focused != focus || p.focusGroup != group {
			t.Fatal("context lost")
		}
	}
	p.move(1)
	check("addMenu editProfile default window remove all search")
	press(p, "e")
	p.submit()
	if p.action != "label" {
		t.Fatal(p.action)
	}
	for _, r := range "aefwx?jkhl/q12rRd" {
		if press(p, string(r)) != nil {
			t.Fatal("shortcut fired")
		}
	}
	if string(p.edit) != "aefwx?jkhl/q12rRd" || p.selected() != "beta" {
		t.Fatal(string(p.edit))
	}
	esc()
	esc()
	for _, n := range []string{"beta", "gamma"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Studio"
		p.cfg.Profiles[n] = pr
	}
	p.selectName("beta")
	check("addMenu editProfile all search")
	for _, k := range []string{"f", "w", "x", "d", "R"} {
		if press(p, k) != nil || p.mode != "" || p.focusGroup != "" {
			t.Fatal(k)
		}
	}
	press(p, " ")
	p.move(1)
	check("addMenu editProfile default window remove all")
	press(p, "x")
	if p.mode != "confirm" || p.action != "remove" || p.target != "gamma" || p.submit() != nil {
		t.Fatal("remove guard")
	}
	esc()
	esc()
	p.key(tea.KeyMsg{Type: tea.KeyTab})
	check("search")
	p.selectName("Behavior")
	press(p, " ")
	check("search")
	if press(p, "q") == nil {
		t.Fatal("quit unavailable")
	}
}

func TestDefaultByMouseAndKey(t *testing.T) {
	p := synthetic(t)
	for n, pr := range p.cfg.Profiles {
		pr.CodexHome = t.TempDir()
		if n != "alpha" {
			pr.Group = "Studio"
		}
		p.cfg.Profiles[n] = pr
	}
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	p.call = func(name, id string, args ...string) (any, error) {
		if id != name || !slices.Equal(args, []string{"default", name}) {
			t.Fatal(name, id, args)
		}
		return nil, config.Update(func(c *config.Config) error { c.DefaultProfile = name; return nil })
	}
	p.move(1)
	press(p, " ")
	p.move(1)
	set := func(cmd tea.Cmd, name string) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no default request")
		}
		p.Update(cmd())
		q, err := newPane(p.ctx, "", nil, nil)
		if err != nil || q.cfg.DefaultProfile != name || p.cfg.DefaultProfile != name || p.selected() != name {
			t.Fatal("wrong default", name, err)
		}
		for _, line := range strings.Split(ansi.Strip(p.View()), "\n") {
			if strings.Contains(line, name) && strings.Contains(line, "★") {
				return
			}
		}
		t.Fatal("missing star")
	}
	set(press(p, "f"), "gamma")
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	p.move(-1)
	line := strings.Split(ansi.Strip(p.View()), "\n")[p.h-1]
	set(p.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, X: strings.Index(line, "Default"), Y: p.h - 1}), "alpha")
}

func TestWindowHostRequiresMatchingTerminal(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("WT_SESSION", "session")
	t.Setenv("WEZTERM_PANE", "0")
	t.Setenv("WEZTERM_UNIX_SOCKET", "stale")
	t.Setenv("WEZTERM_EXECUTABLE", "C:/other/wezterm.exe")
	for _, image := range []string{"", "C:/demo/wezterm-gui.exe", "cmd.exe", "powershell.exe"} {
		if host, _ := nativeTerminal("window", image); host != "" {
			t.Fatal(image, host)
		}
	}
	if host, bin := nativeTerminal("window", "C:/demo/WindowsTerminal.exe"); host != "wt" || !strings.HasSuffix(bin, `\Microsoft\WindowsApps\wt.exe`) {
		t.Fatal(host, bin)
	}
}

func TestSystemWindowFallback(t *testing.T) {
	exe, cwd, id := "C:/app folder/codxs.exe", "C:/work; project", "stable"
	calls := 0
	fallback := func() error { calls++; return nil }
	missing := t.TempDir() + "/missing.exe"
	launch := func(ctx context.Context, mode string, args []string) error {
		return dispatchTerminal(ctx, mode, missing, args, fallback)
	}
	if err := launch(t.Context(), "window", terminalArgs("wt", "window", cwd, exe, id)); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	if err := launch(t.Context(), "window", []string{"missing"}); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	if err := launch(t.Context(), "tab", []string{"missing"}); err != errTerminal || calls != 2 {
		t.Fatal(err, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := launch(ctx, "window", nil); err != context.Canceled || calls != 2 {
		t.Fatal(err, calls)
	}
}
