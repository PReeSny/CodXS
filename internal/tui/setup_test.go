package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestSetupDiscovery(t *testing.T) {
	root := t.TempDir()
	standard := filepath.Join(root, ".codex")
	custom := filepath.Join(root, "João Studio")
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("CODEX_HOME", custom)
	t.Setenv("CODXS_HOME", filepath.Join(root, "registry"))
	t.Setenv("CODXS_CATALOG_HOME", filepath.Join(root, "catalog"))
	for _, h := range []string{standard, custom} {
		if e := os.Mkdir(h, 0700); e != nil {
			t.Fatal(e)
		}
	}
	// Resolve only the parent. The expected children must remain distinct
	// even when TEMP itself uses an 8.3 alias or an NTFS junction.
	parent, err := config.NativePath(root)
	if err != nil {
		t.Fatal(err)
	}
	wantCustom := filepath.Join(parent, "João Studio")
	wantStandard := filepath.Join(parent, ".codex")
	customID, err := config.DirectoryID(custom)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	open := func() *pane {
		p, e := newPane(context.Background(), "", func(_, _ string, args ...string) (any, error) {
			calls++
			if args[0] != "confirm-import" || args[1] != wantCustom || args[3] != customID || args[4] != "keep" {
				t.Fatal(args)
			}
			return nil, nil
		}, nil)
		if e != nil {
			t.Fatal(e)
		}
		p.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
		return p
	}
	capture := func(p *pane, n string) {
		v := ansi.Strip(p.View())
		if strings.Contains(v, "PRIVATE") {
			t.Fatal("credential exposed")
		}
		if d := os.Getenv("CODXS_TEST_FRAMES"); d != "" {
			if e := os.WriteFile(filepath.Join(d, n+".txt"), []byte(v), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	p := open()
	if len(p.setup.homes) != 0 {
		t.Fatal("empty directory")
	}
	capture(p, "empty")
	p.setup.missing = true
	capture(p, "missing")
	if e := os.WriteFile(filepath.Join(standard, "auth.json"), []byte("PRIVATE invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	p = open()
	if len(p.setup.homes) != 1 || !strings.Contains(p.View(), "Existing Codex setup detected") || strings.Contains(p.View(), "Signed in") {
		t.Fatal(p.View())
	}
	capture(p, "detected")
	enter := func() { p.key(tea.KeyMsg{Type: tea.KeyEnter}) }
	enter()
	if p.action != "confirmImport" || p.menu()[p.choice].value != "confirm" {
		t.Fatal(p.View())
	}
	capture(p, "confirm")
	p.move(1)
	enter()
	if calls != 0 || p.mode != "" {
		t.Fatal("cancel")
	}
	t.Setenv("CODEX_HOME", standard)
	if len(open().setup.homes) != 1 {
		t.Fatal("alias")
	}
	t.Setenv("CODEX_HOME", custom)
	if e := os.WriteFile(filepath.Join(custom, "config.toml"), []byte("cli_auth_credentials_store=\"keyring\""), 0600); e != nil {
		t.Fatal(e)
	}
	p = open()
	if len(p.setup.homes) != 2 || p.setup.homes[0].path != wantCustom || p.setup.homes[1].path != wantStandard || p.setup.homes[0].id == p.setup.homes[1].id {
		t.Fatalf("homes=%v, want %q then %q", p.setup.homes, wantCustom, wantStandard)
	}
	p.mouse(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 4, Y: contentTop})
	if p.action != "chooseHome" {
		t.Fatal(p.View())
	}
	enter()
	p.move(-1)
	p.key(tea.KeyMsg{Type: tea.KeySpace})
	if p.setup.makeDefault || calls != 0 {
		t.Fatal("checkbox")
	}
	p.move(1)
	if cmd := p.submit(); cmd == nil {
		t.Fatal("missing import")
	} else {
		cmd()
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	p = open()
	p.Update(tea.WindowSizeMsg{Width: 36, Height: 7})
	p.move(2)
	if !strings.Contains(p.View(), "Skip for now") {
		t.Fatal(p.View())
	}
	enter()
	p = open()
	if !p.cfg.SkipSetup || len(p.setup.homes) != 0 {
		t.Fatal("skip not retained")
	}
	p.move(2)
	enter()
	if p.action != "chooseHome" {
		t.Fatal("rediscovery")
	}
}

func TestMissingCLIStopsBeforeAdd(t *testing.T) {
	p := synthetic(t)
	clear(p.cfg.Profiles)
	t.Setenv("CODXS_CODEX_BIN", filepath.Join(t.TempDir(), "missing", "codex.exe"))
	p.call = func(_, _ string, args ...string) (any, error) {
		t.Fatal("unexpected registration", args)
		return nil, nil
	}
	if cmd := p.do("add"); cmd != nil || p.action != "nativeMenu" || p.working != "" {
		t.Fatal(p.action)
	}
}
