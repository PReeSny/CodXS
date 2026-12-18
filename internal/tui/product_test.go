package tui

import (
	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"slices"
	"strings"
	"testing"
)

func TestWorkspaceControlsPreserveLaunchPolicy(t *testing.T) {
	for _, pref := range []config.Preferences{{}, {Permission: "standard"}, {YOLO: true}, {Permission: "custom", Sandbox: "read-only", Approval: "never"}} {
		p := synthetic(t)
		pr := p.cfg.Profiles["alpha"]
		pr.Preferences = pref
		pr.CodexHome = t.TempDir()
		p.cfg.Profiles["alpha"] = pr
		for _, auth := range []string{"Signed in", "Signed out", "Stored"} {
			p.reports["alpha"] = report{auth: auth}
			p.editWorkspace()
			want := []string{"label", "accountName", "remove"}
			if auth == "Signed out" {
				want = []string{"label", "accountName", "login", "remove"}
			}
			var got []string
			for _, o := range p.choices {
				got = append(got, o.value)
			}
			if !slices.Equal(got, want) {
				t.Fatal(auth, got)
			}
			p.cancelForm()
		}
		if press(p, "y") != nil || p.mode != "" {
			t.Fatal("permission shortcut")
		}
		p.palette()
		for _, o := range p.choices {
			if o.value == "permissions" || o.value == "advanced" || o.key == "y" || strings.Contains(o.label, "Permissions") {
				t.Fatal(o)
			}
		}
		if p.cfg.Profiles["alpha"].Preferences != pref {
			t.Fatal("changed launch policy")
		}
	}
}

func TestReviewExternalAndSettings(t *testing.T) {
	p := synthetic(t)
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true}
	b := p.cfg.Profiles["beta"]
	b.External = true
	b.Identity = "folder"
	p.cfg.Profiles["beta"] = b
	p.do("sharedMenu")
	for _, item := range p.resourceOptions() {
		if item.action == "share/status" {
			t.Fatal("selectable status")
		}
	}
	p.changeSharing("recipients")
	press(p, "beta")
	p.submit()
	if p.action != "recipientInfo" || p.submit() != nil {
		t.Fatal("inspection must not write")
	}
	if p.action != "authorize" || p.mode != "confirm" {
		t.Fatal("unguarded external")
	}
	p.call = func(name, id string, args ...string) (any, error) {
		if name != "beta" || id != "beta" || !slices.Equal(args, []string{"sharing", "recipient", "beta", "on"}) {
			t.Fatal(name, id, args)
		}
		return nil, nil
	}
	press(p, "yes")
	p.submit()()
	p.working = ""
	p.switchTo(0)
	press(p, "3")
	press(p, "4")
	if p.section != 0 {
		t.Fatal("hidden navigation")
	}
	press(p, "2")
	p.selectName("Behavior")
	p.do("setting")
	if !p.focused || p.mode != "" {
		t.Fatal("duplicate menu")
	}
	p.key(tea.KeyMsg{Type: tea.KeyDown})
	if p.field != 0 || strings.Contains(p.View(), "Keyboard shortcuts") {
		t.Fatal("obsolete shortcuts field")
	}
}
func TestModelOverridesRemainOutsideLauncher(t *testing.T) {
	p := synthetic(t)
	pr := p.cfg.Profiles["alpha"]
	pr.Model, pr.Effort = "saved", "high"
	p.cfg.Profiles["alpha"] = pr
	if press(p, "m") != nil || p.mode != "" {
		t.Fatal("obsolete shortcut")
	}
	p.palette()
	for _, o := range p.menu() {
		if strings.Contains(strings.ToLower(o.label), "model") || strings.Contains(o.label, "Reasoning") {
			t.Fatal(o)
		}
	}
	p.editWorkspace()
	if strings.Contains(p.View(), "Model") || strings.Contains(p.View(), "Reasoning") || p.cfg.Profiles["alpha"].Preferences != pr.Preferences {
		t.Fatal(p.choices)
	}
}
func TestAddUsesGeneratedRegistration(t *testing.T) {
	p := synthetic(t)
	p.call = func(n, id string, args ...string) (any, error) {
		if id != "" || len(args) != 2 || args[0] != "add" || !strings.HasPrefix(args[1], "account-") || config.ValidateProfileName(args[1]) != nil {
			t.Fatal(args)
		}
		return nil, nil
	}
	press(p, "a")
	cmd := p.submit()
	if cmd == nil {
		t.Fatal("blank registration rejected")
	}
	cmd()
}

func TestWelcomeAndImportRetry(t *testing.T) {
	for _, k := range []tea.KeyType{tea.KeySpace, tea.KeyEnter} {
		p := synthetic(t)
		clear(p.cfg.Profiles)
		p.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
		if !strings.Contains(p.View(), "No accounts yet") {
			t.Fatal(p.View())
		}
		p.move(1)
		p.key(tea.KeyMsg{Type: k})
		if p.action != "home" || !strings.HasPrefix(p.first, "account-") {
			t.Fatal(p.action)
		}
		press(p, "missing folder")
		p.call = func(_, id string, args ...string) (any, error) {
			if id != "" || args[0] != "import" || args[2] != "missing folder" {
				t.Fatal(args)
			}
			return nil, LaunchIssue("directory")
		}
		p.Update(p.submit()())
		if string(p.edit) != "missing folder" || p.mode != "input" {
			t.Fatal("lost import")
		}
		p.cancelForm()
		p.move(-1)
		if p.key(tea.KeyMsg{Type: k}) == nil || p.working != "add" {
			t.Fatal("no add")
		}
	}
}
