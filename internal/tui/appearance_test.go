package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestAppearanceDefaultsAndBars(t *testing.T) {
	p := synthetic(t)
	t.Setenv("TERM", "xterm-256color")
	for key, want := range map[string]string{"spacing": "compact", "selection": "arrow", "alignment": "centered", "bars": "blocks", "startup": "Accounts", "paths": "hide", "theme": "Monochrome", "background": "native"} {
		if p.settings[key] != want {
			t.Fatal(key)
		}
		if err := p.settings.Set(key, "invalid!"); err == nil {
			t.Fatal(key)
		}
	}
	if !strings.Contains(ansi.Strip(p.View()), "Accounts") || !strings.Contains(p.usageBar(50, 23), "■·") {
		t.Fatal("expected Accounts with block bars")
	}
	for _, mode := range strings.Fields("classic smooth blocks text") {
		p.settings["bars"] = mode
		for percent := 0; percent <= 100; percent++ {
			bar := p.usageBar(percent, 23)
			if mode != "text" && lipgloss.Width(bar) != 21 {
				t.Fatal(bar)
			}
		}
	}
	p.settings["bars"] = "smooth"
	if !strings.Contains(p.usageBar(53, 23), "▌") || p.usageBar(53, 7) != "53%" {
		t.Fatal("subcell or narrow fallback")
	}
	t.Setenv("TERM", "dumb")
	if !strings.Contains(p.usageBar(53, 23), "#") {
		t.Fatal("plain fallback")
	}
}

func TestDirectSettings(t *testing.T) {
	p := synthetic(t)
	p.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	p.call = func(_, _ string, args ...string) (any, error) {
		if args[0] != "settings" {
			t.Fatal(args)
		}
		return config.UpdateUI(args[1], args[2], false)
	}
	key := func(k tea.KeyType) tea.Cmd { _, cmd := p.Update(tea.KeyMsg{Type: k}); return cmd }
	key(tea.KeyTab)
	p.selectName("Privacy")
	key(tea.KeyEnter)
	for _, k := range []tea.KeyType{tea.KeyLeft, tea.KeyRight, tea.KeyTab} {
		if key(k) != nil || p.mode != "" || !p.focused || p.settings["email"] != "masked" {
			t.Fatal("unexpected action", k)
		}
	}
	save := func(cmd tea.Cmd, name, want string) {
		t.Helper()
		if cmd == nil || p.mode != "" {
			t.Fatal("missing direct change", name)
		}
		p.Update(cmd())
		if saved, err := config.LoadUI(); err != nil || saved[name] != want || p.settings[name] != want || !p.focused {
			t.Fatal(name, want, saved, err)
		}
	}
	key(tea.KeySpace)
	key(tea.KeyDown)
	key(tea.KeyEsc)
	if p.settings["email"] != "masked" {
		t.Fatal("cancel wrote")
	}
	key(tea.KeyEnter)
	key(tea.KeyDown)
	save(key(tea.KeySpace), "email", "full")
	key(tea.KeySpace)
	key(tea.KeyUp)
	save(key(tea.KeyEnter), "email", "masked")
	key(tea.KeyEsc)
	click := func(label, target string) tea.Cmd {
		t.Helper()
		for y, row := range strings.Split(ansi.Strip(p.View()), "\n") {
			if !strings.Contains(row, label) {
				continue
			}
			x := strings.LastIndex(row, target)
			if x < 0 {
				t.Fatal(row, target)
			}
			_, cmd := p.Update(tea.MouseMsg{X: lipgloss.Width(row[:x]), Y: y, Button: tea.MouseButtonLeft})
			return cmd
		}
		t.Fatal("missing row", label)
		return nil
	}
	for _, width := range []int{144, 48} {
		p.Update(tea.WindowSizeMsg{Width: width, Height: 35})
		if click("Show email", "Show email") != nil || !p.focused || p.action != "selectValue" {
			t.Fatal("label click")
		}
		key(tea.KeyEsc)
		if click("Show email", "›") != nil || p.mode != "pick" || p.settings["email"] != "masked" {
			t.Fatal("unexpected write")
		}
		key(tea.KeyEsc)
		if !strings.Contains(footerText(p.footerActions()), "? Commands") {
			t.Fatal("hint")
		}
	}
	key(tea.KeyEsc)
	p.selectName("Behavior")
	key(tea.KeyEnter)
	p.field = slices.Index(settingGroups["Behavior"], "default")
	for _, k := range []tea.KeyType{tea.KeyEnter, tea.KeySpace} {
		if key(tea.KeyLeft) != nil || key(tea.KeyRight) != nil || !p.focused || p.mode != "" {
			t.Fatal("arrows on submenu")
		}
		key(k)
		if p.mode != "pick" || p.settingKey != "default" || p.action != "adminTarget" {
			t.Fatal("default submenu", k)
		}
		key(tea.KeyEsc)
		if p.mode != "" || !p.focused {
			t.Fatal("submenu back")
		}
	}
}

func TestAppearanceGeometry(t *testing.T) {
	p := synthetic(t)
	for _, width := range []int{48, 76, 120} {
		for _, spacing := range strings.Fields("compact comfortable spacious") {
			for _, style := range strings.Fields("classic arrow highlight underline") {
				for _, align := range strings.Fields("left centered") {
					p.settings["spacing"], p.settings["selection"], p.settings["alignment"] = spacing, style, align
					for _, section := range []int{0, 3} {
						p.section = section
						p.Update(tea.WindowSizeMsg{Width: width, Height: 33})
						x, y := p.origin()
						if align == "left" && x != 0 || 2*y+p.h < 32 || 2*y+p.h > 33 {
							t.Fatal(x, y, p.h)
						}
						for _, line := range strings.Split(p.View(), "\n") {
							if lipgloss.Width(line) != width {
								t.Fatal(width, style, spacing, ansi.Strip(line))
							}
						}
					}
				}
			}
		}
	}
}
func TestFreshResourceDefaults(t *testing.T) {
	p := synthetic(t)
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	p.cfg = c
	if len(p.resourceOptions()) != 8 {
		t.Fatal("missing sharing controls")
	}
	for _, key := range []string{"enabled", "mcp", "skills", "instructions", "auto"} {
		p.settingKey = key
		if p.savedValue() != "on" {
			t.Fatal(key)
		}
	}
}

func TestSharedSettingArrows(t *testing.T) {
	p := synthetic(t)
	p.switchTo(3)
	p.selectName("Shared Resources")
	p.key(tea.KeyMsg{Type: tea.KeySpace})
	p.call = func(_, _ string, args ...string) (any, error) {
		if strings.Join(args, " ") != "sharing enabled on" {
			t.Fatal(args)
		}
		return nil, nil
	}
	if p.key(tea.KeyMsg{Type: tea.KeyRight}) != nil || p.mode != "" {
		t.Fatal("unexpected write")
	}
	p.key(tea.KeyMsg{Type: tea.KeySpace})
	p.move(1)
	p.submit()()
}

func TestSharedResourcesKeyboard(t *testing.T) {
	p := synthetic(t)
	press(p, "2")
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if !p.focused || p.field != 2 {
		t.Fatal("status should not be a control")
	}
	if len(p.resourceOptions()) != 1 {
		t.Fatal("sharing must start collapsed")
	}
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true}
	want := []string{"enabled", "source", "recipients", "mcp", "skills", "instructions", "auto", "preview"}
	opts := p.resourceOptions()
	if len(opts) != len(want) {
		t.Fatal(opts)
	}
	for i, option := range opts {
		if option.action != "share/"+want[i] || p.field != i+2 {
			t.Fatal(option, p.field)
		}
		p.key(tea.KeyMsg{Type: tea.KeyDown})
	}
	cmd := p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || p.working != "review" || p.section != 3 {
		t.Fatal("expected source preview")
	}
}

func TestAccountRoutes(t *testing.T) {
	p := synthetic(t)
	p.palette()
	for _, target := range []string{"addMenu", "window", "all"} {
		if !slices.ContainsFunc(p.choices, func(o option) bool { return o.value == target }) {
			t.Fatal(target)
		}
	}
	p.mode = ""
	for _, n := range []string{"alpha", "beta"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Pair"
		p.cfg.Profiles[n] = pr
	}
	p.selectName("alpha")
	p.editAccount()
	p.choice = 2
	p.submit()
	if p.selected() != "beta" || p.focusGroup != "Pair" || !strings.Contains(p.caption, "Edit Workspace") {
		t.Fatal("wrong workspace")
	}
	if len(p.choices) == 0 || p.choices[0].value != "label" {
		t.Fatal(p.choices)
	}
}

func TestSettingsColumnsAndContext(t *testing.T) {
	p := synthetic(t)
	key := func(k tea.KeyType) tea.Cmd { return p.key(tea.KeyMsg{Type: k}) }
	if p.settings["time"] != "local" {
		t.Fatal("time default")
	}
	p.settings["time"] = "UTC"
	p.settings["paths"] = "show"
	p.cfg.Sharing = &config.Sharing{}
	for _, width := range []int{40, 48, 60, 80, 110} {
		p.Update(tea.WindowSizeMsg{Width: width, Height: 35})
		for _, tab := range []int{0, 3} {
			p.switchTo(tab)
			if !strings.Contains(ansi.Strip(p.View()), "? Commands") {
				t.Fatal("missing switch", width, tab)
			}
		}
		col := -1
		for _, category := range preferences {
			p.selectName(category)
			for _, row := range p.details(width - p.split() - 3) {
				if row.action == "" {
					continue
				}
				label, value, ok := strings.Cut(row.text, "  ")
				if strings.Contains(row.text, "›") {
					t.Fatal(row)
				}
				if !ok {
					continue
				}
				if label == "" || strings.TrimSpace(value) == "" {
					t.Fatal(row)
				}
				at := lipgloss.Width(row.text) - lipgloss.Width(strings.TrimLeft(value, " "))
				if col < 0 {
					col = at
				}
				if at != col || at >= width-p.split()-2 {
					t.Fatal(width, category, col, row)
				}
			}
		}
	}
	if !slices.Equal(settingGroups["Advanced"], []string{"native", "diagnostics", "reset"}) || !slices.Equal(settingGroups["Privacy"], []string{"email"}) || !slices.Equal(settingGroups["Behavior"], []string{"default"}) {
		t.Fatal(settingGroups)
	}
	p.selectName("Behavior")
	if slices.Contains(preferences, "Appearance") || strings.Contains(p.View(), "Open Codex in") {
		t.Fatal("removed settings visible")
	}
	if strings.Contains(p.View(), "Time zone") || strings.Contains(p.View(), "Expand on startup") {
		t.Fatal("legacy controls")
	}
	for _, k := range []tea.KeyType{tea.KeyRight, tea.KeyLeft} {
		key(k)
	}
	if p.focused || p.mode != "" || p.selected() != "Behavior" {
		t.Fatal("horizontal key acted")
	}
	key(tea.KeyEnter)
	p.field = 1
	if strings.Contains(ansi.Strip(p.View()), "Tab Switch") {
		t.Fatal("nested shortcut")
	}
	key(tea.KeyUp)
	key(tea.KeySpace)
	key(tea.KeyDown)
	key(tea.KeyTab)
	if p.mode != "pick" || p.action != "adminTarget" || p.choice != 1 || p.settings["session"] != "replace" {
		t.Fatal("selector changed settings")
	}
	key(tea.KeyEsc)
	if p.mode != "" || !p.focused {
		t.Fatal("selector escaped too far")
	}
	key(tea.KeyEsc)
	if p.focused || p.section != 3 {
		t.Fatal("field escaped too far")
	}
	key(tea.KeyTab)
	if p.section != 0 {
		t.Fatal("tab failed")
	}
}

func TestInstructionSelector(t *testing.T) {
	p := synthetic(t)
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha"}
	p.do("sharedMenu")
	p.Update(tea.WindowSizeMsg{Width: 104, Height: 30})
	for y, row := range strings.Split(ansi.Strip(p.View()), "\n") {
		if x := strings.Index(row, "Global Instructions"); x >= 0 {
			p.Update(tea.MouseMsg{X: lipgloss.Width(row[:x]), Y: y, Button: tea.MouseButtonLeft})
			break
		}
	}
	if p.settingKey != "instructions" || p.mode != "pick" || p.choice != 0 {
		t.Fatal("mouse selector", p.mode, p.settingKey)
	}
	p.key(tea.KeyMsg{Type: tea.KeyDown})
	if p.choice != 1 || p.cfg.Sharing.Instructions {
		t.Fatal("navigation wrote configuration")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.mode != "" || p.cfg.Sharing.Instructions {
		t.Fatal("escape")
	}
	p.key(tea.KeyMsg{Type: tea.KeySpace})
	if p.mode != "pick" || p.settingKey != "instructions" {
		t.Fatal("space")
	}
	p.key(tea.KeyMsg{Type: tea.KeyDown})
	cmd := p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || p.working != "sharing" {
		t.Fatal("expected setting transaction")
	}
}
func TestReviewExistingInstructions(t *testing.T) {
	for _, verb := range []string{"adopt", "prepend"} {
		p := synthetic(t)
		p.Update(tea.WindowSizeMsg{Width: 110, Height: 40})
		p.do("sharedMenu")
		p.cfg.Sharing = &config.Sharing{SourceID: "alpha", Instructions: true}
		plan := sharedmcp.InstructionPlan{State: "Conflict", Adopt: verb == "adopt", Prepend: verb == "prepend"}
		p.showReview(record{"enabled": true, "instructions": true, "skills": false, "mcp": false, "source": "alpha", "source_id": "alpha", "review": "token", "profiles": record{"beta": record{"id": "beta", "instructions": plan}}, "pending": []string{"beta"}, "excluded": []string{"gamma"}})
		if p.menu()[p.choice].value != "keep/beta" {
			t.Fatal("default must keep local content")
		}
		index := slices.IndexFunc(p.menu(), func(o option) bool { return o.value == verb+"/beta" })
		if index < 0 {
			t.Fatal("missing contextual action", verb)
		}
		p.choice = index
		if p.submit() != nil || p.mode != "confirm" || p.submit() != nil || p.working != "" {
			t.Fatal("unguarded action")
		}
		p.key(tea.KeyMsg{Type: tea.KeyEsc})
		if p.action != "review" || p.working != "" {
			t.Fatal("lost review on cancel")
		}
		p.choice = index
		p.submit()
		called := false
		p.call = func(_, _ string, args ...string) (any, error) {
			called = true
			if strings.Join(args, " ") != "sharing sync token --"+verb+"-instructions beta" {
				t.Fatal(args)
			}
			return record{}, nil
		}
		p.edit = []rune("yes")
		cmd := p.submit()
		if cmd == nil {
			t.Fatal("no confirmation")
		}
		cmd()
		if !called {
			t.Fatal("missing reviewed request")
		}
	}
}
