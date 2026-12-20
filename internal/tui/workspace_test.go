package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/config"
)

func synthetic(t testing.TB) *pane {
	t.Helper()
	t.Setenv("CODXS_HOME", t.TempDir())
	p, err := newPane(context.Background(), "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.renderer.SetColorProfile(termenv.TrueColor)
	for _, n := range []string{"alpha", "beta", "gamma"} {
		p.cfg.Profiles[n] = config.Profile{ID: n}
	}
	p.cfg.DefaultProfile = "alpha"
	p.cfg.Sharing = nil // Existing registry without a sharing policy.
	return p
}
func press(p *pane, s string) tea.Cmd { return p.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }

func TestNativeBackground(t *testing.T) {
	p := synthetic(t)
	p.Update(tea.WindowSizeMsg{Width: 117, Height: 34})
	if p.settings["background"] != "native" {
		t.Fatal("expected native default")
	}
	p.settings["selection"] = "highlight"
	for _, theme := range []string{"Monochrome", "Custom", "External"} {
		p.settings["theme"] = theme
		p.settings["colors"] = "#112233 #EDEDED #858585 #FFFFFF"
		p.colors = "#112233 #EDEDED #858585 #FFFFFF"

		base := "48;2;17;34;51m"
		if theme == "Monochrome" {
			p.colors, _ = config.ThemeColors(theme)

			base = "48;2;16;16;16m"
		}
		for section := range sections {
			p.section = section
			for _, mode := range []string{"", "input", "confirm", "palette", "pick", "search"} {
				p.choices = []option{{"", "Test option", "test"}}
				p.begin(mode, "Test", "", "")
				p.settings["background"] = "native"
				view := p.View()
				if strings.Contains(view, "48;2;") {
					t.Fatalf("unexpected native background %s %d %s", theme, section, mode)
				}
				if strings.Contains(view, "alpha *    ") {
					t.Fatal("highlight extends across empty cells")
				}
				p.settings["background"] = "solid"
				solid := p.View()
				if !strings.Contains(solid, base) || strings.ReplaceAll(ansi.Strip(solid), "Solid › ", "Native ›") != ansi.Strip(view) {
					t.Fatalf("solid background or layout mismatch %s %d %s", theme, section, mode)
				}
			}
		}
	}
}

func TestWorkspaceSizingAndColors(t *testing.T) {
	p := synthetic(t)
	p.settings["selection"] = "arrow"
	if strings.Contains(p.View(), "48;2;") || !strings.Contains(p.View(), "›") {
		t.Fatal("arrow default")
	}
	p.settings["selection"] = "highlight"
	v := p.View()
	for _, code := range []string{"237;237;237", "170;170;170", "›"} {
		if !strings.Contains(v, code) {
			t.Errorf("missing %s: %q", code, v[:min(len(v), 180)])
		}
	}
	p.settings["theme"] = "Custom"
	p.settings["colors"] = "#000000 #FF0000 #808080 #0000FF"
	p.settings["background"] = "native"
	if v = p.View(); !strings.Contains(v, "255;0;0") || strings.Contains(v, "48;2;0;0;0m") {
		t.Fatal("custom or native theme")
	}
	for _, w := range []int{24, 32, 38, 42, 58, 60, 76, 118, 225} {
		for _, h := range []int{7, 13, 32} {
			p.Update(tea.WindowSizeMsg{Width: w, Height: h})
			for section := range sections {
				p.section = section
				for _, mode := range []string{"", "palette", "input", "search"} {
					p.begin(mode, "Prompt", "", strings.Repeat("界", 40))
					lines := strings.Split(p.View(), "\n")
					if len(lines) != h {
						t.Fatal(len(lines), h)
					}
					for _, l := range lines {
						if lipgloss.Width(l) != w {
							t.Fatalf("width %d expected %d %q", lipgloss.Width(l), w, ansi.Strip(l))
						}
					}
				}
			}
		}
	}
}
func TestWorkspaceInput(t *testing.T) {
	p := synthetic(t)
	press(p, "j")
	if p.selected() != "beta" {
		t.Fatal("vim")
	}
	p.Update(tea.MouseMsg{X: 4, Y: p.accountLayout(p.list())[2].y + contentTop, Button: tea.MouseButtonLeft})
	if p.selected() != "gamma" {
		t.Fatal("click")
	}
	p.Update(tea.MouseMsg{X: 1, Y: 4, Button: tea.MouseButtonWheelUp})
	if p.selected() != "beta" {
		t.Fatal("wheel")
	}
	p.settings["mouse"] = "off"
	p.Update(tea.MouseMsg{X: 1, Y: 4, Button: tea.MouseButtonWheelUp})
	if p.selected() != "alpha" {
		t.Fatal("legacy mouse setting disabled automatic input")
	}
	press(p, "/")
	press(p, "gam")
	if p.selected() != "gamma" {
		t.Fatal("filter")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.selected() != "alpha" || p.query != "" {
		t.Fatal("lost selection")
	}
	p.key(tea.KeyMsg{Type: tea.KeyCtrlP})
	if p.mode != "" {
		t.Fatal("retired Ctrl+P")
	}
	p.key(tea.KeyMsg{Type: tea.KeyTab})
	if p.section != 3 {
		t.Fatal("tab")
	}
	p.settings["keys"] = "v b h l / r q"
	press(p, "v")
	if p.selected() != "Shared Resources" {
		t.Fatal("custom shortcut active")
	}
	press(p, "j")
	if p.selected() != "Privacy" {
		t.Fatal("canonical movement")
	}
	p.settings["mouse"] = "on"
	p.Update(tea.MouseMsg{X: p.tabsStart() + 3, Y: 0, Button: tea.MouseButtonLeft})
	if p.section != 0 {
		t.Fatal("tab click")
	}
	press(p, "?")
	press(p, "Add account")
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	p.key(tea.KeyMsg{Type: tea.KeyDown})
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if p.mode != "input" {
		t.Fatal(p.mode)
	}
	p.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	press(p, "ac")
	p.key(tea.KeyMsg{Type: tea.KeyLeft})
	press(p, "b")
	p.key(tea.KeyMsg{Type: tea.KeySpace})
	if string(p.edit) != "ab c" {
		t.Fatal(string(p.edit))
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.action != "addMenu" {
		t.Fatal("expected account options")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.mode != "palette" {
		t.Fatal("expected previous menu")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if press(p, "y") != nil || p.mode != "" {
		t.Fatal("retired shortcut active")
	}
	p.finish(result{action: "default", err: errors.New("PRIVATE_MARKER")})
	if strings.Contains(p.View(), "PRIVATE_MARKER") {
		t.Fatal("error leak")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.mode == "pick" && p.action == "editProfile" {
		p.key(tea.KeyMsg{Type: tea.KeyEsc})
	}
	p.finish(result{action: "add", err: errors.New("failure")})
	press(p, "a")
	if p.action != "addMenu" || p.notice != "" {
		t.Fatal("recovery")
	}
}

func TestAsyncWorkspace(t *testing.T) {
	p := synthetic(t)
	for i := 0; i < 10; i++ {
		n := fmt.Sprint(i)
		p.cfg.Profiles[n] = config.Profile{ID: n}
	}
	var active, peak atomic.Int32
	start := time.Now().UTC().Truncate(time.Second)
	reset := start.Add(2 * time.Hour).Unix()
	p.call = func(n, id string, args ...string) (any, error) {
		d := record{"id": id}
		switch args[0] {
		case "daemon":
			if args[1] != "status" {
				t.Error("side effect")
			}
			cur := active.Add(1)
			defer active.Add(-1)
			for prev := peak.Load(); cur > prev; prev = peak.Load() {
				if peak.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			d["healthy"], d["running"] = true, true
		case "account":
			d["authenticated"] = true
		case "limits":
			if n != "alpha" {
				break
			}
			d["limits"] = appserver.Quota{Primary: &appserver.Window{Used: 21, Reset: &reset, Minutes: new(int64(300))}}
		default:
			t.Errorf("unexpected call %s", args[0])
		}
		return d, nil
	}
	cmd := p.refresh(true, false)
	if next := p.refresh(true, false); next != nil {
		t.Fatal("duplicate poll")
	}
	cmds := cmd().(tea.BatchMsg)
	var wg sync.WaitGroup
	ch := make(chan tea.Msg, len(cmds))
	for _, c := range cmds {
		wg.Add(1)
		go func() { defer wg.Done(); ch <- c() }()
	}
	p.View()
	wg.Wait()
	close(ch)
	for msg := range ch {
		p.Update(msg)
	}
	if peak.Load() > 4 || peak.Load() < 2 || len(p.pending) > 0 {
		t.Fatal("unbounded or sequential", peak.Load())
	}
	p.now = start
	p.section = 0
	p.selectName("alpha")
	if s := ansi.Strip(p.View()); !strings.Contains(s, "79%") || !strings.Contains(s, "2h 00m") {
		t.Fatal(s)
	}
	p.Update(report{id: "alpha", state: "Unavailable", stale: true})
	if !strings.Contains(p.View(), "Cached") {
		t.Fatal("lost stale label")
	}
	p.cfg.Profiles["alpha"] = config.Profile{ID: "other"}
	if strings.Contains(p.View(), "79%") {
		t.Fatal("cross-profile cache")
	}
}
func BenchmarkWorkspaceSearch(b *testing.B) {
	p := synthetic(b)
	for i := 0; i < 1000; i++ {
		p.cfg.Profiles[fmt.Sprint(i)] = config.Profile{}
	}
	p.query = "12"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.list()
	}
}
