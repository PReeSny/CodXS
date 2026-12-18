package tui

import (
	"fmt"
	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestFormHistoryAndHiddenPaths(t *testing.T) {
	p := synthetic(t)
	pr := p.cfg.Profiles["alpha"]
	pr.StartDir = "PRIVATE"
	p.cfg.Profiles["alpha"] = pr
	esc := func() { p.key(tea.KeyMsg{Type: tea.KeyEsc}) }
	p.editAccount()
	if strings.Contains(p.View(), "privacy") {
		t.Fatal("global privacy in account")
	}
	press(p, "alpha")
	p.submit()
	if strings.Contains(p.View(), "Start directory") || strings.Contains(p.View(), "PRIVATE") {
		t.Fatal("directory exposed")
	}
	press(p, "Workspace name")
	p.key(tea.KeyMsg{Type: tea.KeyLeft})
	if p.action != "editProfile" {
		t.Fatal("arrow changed default")
	}
	p.submit()
	if p.action != "label" {
		t.Fatal(p.action)
	}
	p.move(-1)
	esc()
	if !strings.HasPrefix(p.caption, "Edit Workspace") || string(p.edit) != "Workspace name" || p.choice != 0 {
		t.Fatal("workspace filter lost")
	}
	esc()
	if !strings.HasPrefix(p.caption, "Edit Account") || string(p.edit) != "alpha" {
		t.Fatal("account lost")
	}
	esc()
	press(p, "a")
	p.choice = 1
	p.submit()
	if p.action != "home" {
		t.Fatal(p.action)
	}
	press(p, "demo")
	esc()
	if p.action != "addMenu" || p.choice != 1 {
		t.Fatal("import lost")
	}
}

func TestLegacyBindingsIgnored(t *testing.T) {
	p := synthetic(t)
	const legacy = "w f h l / r q"
	if _, err := config.UpdateUI("keys", legacy, false); err != nil {
		t.Fatal(err)
	}
	if _, err := config.UpdateUI("email", "hidden", false); err != nil {
		t.Fatal(err)
	}
	q, err := newPane(p.ctx, "", nil, nil)
	if err != nil || q.settings["email"] != "hidden" {
		t.Fatal(err)
	}
	q.cfg = p.cfg
	q.move(1)
	if cmd := press(q, "f"); cmd == nil || q.working != "default" || q.selected() != "beta" {
		t.Fatal("legacy f binding")
	}
	s, err := config.LoadUI()
	if err != nil || s["email"] != "hidden" || s["keys"] != legacy {
		t.Fatal("preferences rewritten")
	}
}

func TestReviewReturnAndReadOnly(t *testing.T) {
	p := synthetic(t)
	p.do("sharedMenu")
	p.cfg.Sharing = &config.Sharing{MCP: true, SourceID: "alpha"}
	p.showReview(record{"source": "alpha", "source_id": "alpha", "profiles": record{"beta": record{"id": "beta"}}, "enabled": true, "mcp": true, "skills": false, "external": []string{"gamma"}, "review": "digest", "targets": []string{"beta"}, "conflicts": []string{"test"}})
	p.choice = 0
	if p.submit() != nil || p.mode != "pick" {
		t.Fatal("information executed")
	}
	p.choice = len(p.choices) - 1
	p.submit()
	if p.action != "preferSource" {
		t.Fatal("conflict authorization missing")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.action != "review" || p.review != "digest" {
		t.Fatal("lost reviewed plan")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.mode != "" || !p.focused || p.selected() != "Shared Resources" {
		t.Fatal("lost settings")
	}
	p.selectName("Advanced")
	p.call = func(n, id string, args ...string) (any, error) {
		if n != "beta" || id != "beta" || strings.Join(args, " ") != "daemon status beta" {
			t.Fatal(n, id, args)
		}
		return record{"running": true, "pid": 10}, nil
	}
	p.changeSetting("daemon")
	p.choice = 1
	p.Update(p.submit()())
	p.choice = 0
	if p.submit() != nil || p.mode != "pick" {
		t.Fatal("status executed")
	}
	p.choice = len(p.choices) - 1
	p.submit()
	if p.mode != "confirm" {
		t.Fatal("unguarded stop")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.action != "adminInfo" {
		t.Fatal("lost status")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.action != "adminTarget" || p.choice != 1 {
		t.Fatal("lost workspace")
	}
}

func TestNormalMenusExcludeTechnicalRoutes(t *testing.T) {
	p := synthetic(t)
	p.reports["alpha"] = report{pid: 42}
	forbidden := map[string]bool{"MCPs": true, "Skills": true, "rename": true, "start": true, "stop": true, "scan": true, "sync": true, "preview": true, "resourceImport": true, "create": true, "edit": true, "rollback": true, "reviewSharing": true}
	check := func() {
		t.Helper()
		for _, o := range p.choices {
			if forbidden[o.value] {
				t.Fatalf("unexpected %q", o.label)
			}
		}
		p.mode = ""
	}
	p.editAccount()
	check()
	p.editWorkspace()
	check()
	p.palette()
	check()
	for _, key := range []string{"s", "u", "o", "n", "f2", "f3", "f4", "f5", "f6"} {
		if press(p, key) != nil || p.mode != "" || p.section != 0 {
			t.Fatal(key)
		}
	}
	p.switchTo(3)
	for _, category := range preferences {
		p.selectName(category)
		p.palette()
		check()
		for _, r := range p.details(60) {
			switch r.action {
			case "option/daemon", "option/instances", "option/installation", "share/MCPs", "share/Skills":
				t.Fatal(r.action)
			}
		}
	}
	p.cfg.Sharing = &config.Sharing{Status: "In sync", Approved: true, SourceID: "alpha", MCP: true, Last: "2026-01-02"}
	if !strings.Contains(p.shareStatus(), "Configuration") {
		t.Fatal(p.shareStatus())
	}
	p.showReview(record{"source": "alpha", "review": "abc", "incompatible": []string{"mobile", "rea", "serena"}})
	if !strings.Contains(p.notice, "not tested") || strings.Count(p.View(), "Incompatible") != 3 {
		t.Fatal("review must distinguish configuration from operation", p.choices)
	}
}

func TestFilteredHeaderRemainsLaunchTarget(t *testing.T) {
	p := synthetic(t)
	for _, n := range []string{"beta", "gamma"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Design"
		p.cfg.Profiles[n] = pr
	}
	p.selectName(groupPrefix + "Design")
	for _, end := range []tea.KeyType{tea.KeyEsc, tea.KeyEnter} {
		press(p, "/")
		press(p, "Design")
		p.key(tea.KeyMsg{Type: end})
		if end == tea.KeyEnter {
			p.key(tea.KeyMsg{Type: tea.KeyEsc})
		}
		if p.query != "" || p.cursorItem() != groupPrefix+"Design" || p.selected() != "" {
			t.Fatal(p.list(), p.row)
		}
		if p.key(tea.KeyMsg{Type: tea.KeyEnter}) != nil || p.focusGroup != "Design" {
			t.Fatal("launched wrong registration")
		}
		p.key(tea.KeyMsg{Type: tea.KeyEsc})
	}
}
func TestInspectRecipientCannotRevoke(t *testing.T) {
	p := synthetic(t)
	pr := p.cfg.Profiles["beta"]
	pr.External = true
	pr.Identity = "dir"
	p.cfg.Profiles["beta"] = pr
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", Recipients: map[string]bool{"beta": true}}
	p.do("sharedMenu")
	p.changeSharing("recipients")
	press(p, "beta")
	for _, want := range []string{"recipientInfo", "revoke"} {
		if p.submit() != nil || p.action != want {
			t.Fatal(p.action)
		}
	}
	p.cancelForm()
	p.cancelForm()
	if !p.cfg.Sharing.Recipients["beta"] || p.action != "recipient" {
		t.Fatal(p.action)
	}
	p.submit()
	p.submit()
	press(p, "yes")
	p.call = func(n, id string, args ...string) (any, error) {
		if id != "beta" || strings.Join(args, " ") != "sharing recipient beta off" {
			t.Fatal(args)
		}
		return nil, nil
	}
	p.submit()()
}

func TestBackgroundReloadTracksLatestSelection(t *testing.T) {
	p := synthetic(t)
	read := p.reload()
	if read == nil || p.reload() != nil || p.working != "" {
		t.Fatal("reload blocks or duplicates")
	}
	p.move(1)
	p.Update(registryRead{base: p.cfg, cfg: p.cfg})
	if p.selected() != "beta" || len(p.pending) != 3 {
		t.Fatal("focus after registry read", p.selected())
	}
	p.key(tea.KeyMsg{Type: tea.KeyTab})
	p.Update(report{id: "beta", state: "Stopped"})
	if p.section != 3 || p.selected() != "Shared Resources" {
		t.Fatal("refresh stole focus")
	}
	delete(p.cfg.Profiles, "gamma")
	p.Update(report{id: "gamma", email: "stale@example.invalid"})
	if p.reports["gamma"].email != "" || p.pending["gamma"] {
		t.Fatal("stale report")
	}
}

func TestReviewConsolidatesFailuresAndProtectsPreview(t *testing.T) {
	p := synthetic(t)
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true}
	p.do("sharedMenu")
	plan := record{"source": "alpha", "source_id": "alpha", "review": "digest", "enabled": true, "mcp": true, "skills": false,
		"failed": []string{"beta"}, "pending": []string{"beta"}, "targets": []string{"gamma"},
		"profiles": record{"beta": record{"id": "beta", "error": "mcp_unavailable"}, "gamma": record{"id": "gamma"}}}
	p.showReview(plan)
	v := p.View()
	if strings.Count(v, "beta") != 1 || !strings.Contains(v, "Blocked · MCP settings unavailable") || !strings.Contains(v, "Only ready destinations") || strings.Contains(v, "Pending") {
		t.Fatal(v)
	}
	if p.submit() != nil || p.mode != "confirm" || p.action != "approve" {
		t.Fatal("unguarded partial apply")
	}
	p.cancelForm()
	plan["targets"] = []string{}
	p.showReview(plan)
	if p.submit() != nil || p.action != "review" || strings.Contains(p.View(), "Apply changes") {
		t.Fatal("failed plan actionable")
	}
	plan["targets"] = []string{"gamma"}
	for _, key := range []string{"source_id", "review", "enabled", "mcp", "profiles"} {
		old := plan[key]
		delete(plan, key)
		p.showReview(plan)
		if p.submit() != nil || p.action != "review" || strings.Contains(p.View(), "Apply changes") {
			t.Fatal("invalid preview", key)
		}
		plan[key] = old
	}
	p.Update(tea.WindowSizeMsg{Width: 64, Height: 10})
	p.showReview(plan)
	if p.submit() != nil || p.action != "review" {
		t.Fatal("applied off-screen action")
	}
	for j := 0; j < 15; j++ {
		p.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	if p.submit() != nil || p.action != "approve" {
		t.Fatal("unreachable confirmation")
	}
}

func TestRecipientActions(t *testing.T) {
	p := synthetic(t)
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true}
	p.changeSharing("recipients")
	if p.choice != 2 || p.choices[2].value != "beta" {
		t.Fatal(p.choices)
	}
	pr := p.cfg.Profiles["gamma"]
	pr.External, pr.Identity = true, "verified"
	p.cfg.Profiles["gamma"] = pr
	p.changeSharing("recipients")
	p.move(1)
	if p.choice != 3 {
		t.Fatal("selected source or managed recipient")
	}
	for i := 0; i < 2; i++ {
		p.mouse(tea.MouseMsg{X: 4, Y: 3 + i, Button: tea.MouseButtonLeft})
		if p.action != "recipient" || p.choice != 3 {
			t.Fatal("static row activated")
		}
	}
	p.mouse(tea.MouseMsg{X: 1, Y: 6, Button: tea.MouseButtonLeft})
	if p.action != "recipientInfo" || p.submit() != nil || p.mode != "confirm" || p.action != "authorize" {
		t.Fatal("missing consent")
	}
}

func TestManagedRecipientSelectionAndScroll(t *testing.T) {
	p := synthetic(t)
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true, Approved: true}
	for i := 0; i < 40; i++ {
		n := fmt.Sprintf("extra%02d", i)
		p.cfg.Profiles[n] = config.Profile{ID: n, DisplayName: "Duplicate"}
	}
	p.do("sharedMenu")
	p.Update(tea.WindowSizeMsg{Width: 70, Height: 12})
	p.changeSharing("recipients")
	for i := 0; i < 42; i++ {
		p.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	id := p.menu()[p.choice].value
	top := p.formTop
	if top == 0 || id != "gamma" {
		t.Fatal(id, top)
	}
	for j, msg := range []tea.Msg{tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeySpace}, tea.MouseMsg{X: 1, Y: contentTop + p.choice - top, Button: tea.MouseButtonLeft}} {
		_, cmd := p.Update(msg)
		if cmd == nil || p.working != "sharing" || p.recipientID != id {
			t.Fatal(j, p.action)
		}
		p.cfg.Sharing.Excluded = map[string]bool{id: j != 1}
		p.Update(result{action: "sharing", name: id, cfg: p.cfg})
		o := p.menu()[p.choice]
		if p.action != "recipient" || o.value != id || (o.label == "Excluded") != (j != 1) || p.formTop != top {
			t.Fatal(j, p.action, o)
		}
	}
}
