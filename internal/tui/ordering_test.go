package tui

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/monitor"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func orderedFixture(t *testing.T) *pane {
	t.Helper()
	p := synthetic(t)
	for n, label := range map[string]string{"alpha": "Zulu", "beta": "apple", "gamma": "", "other": ""} {
		pr := config.Profile{ID: "id-" + n, CodexHome: t.TempDir(), DisplayName: label}
		r := cached(pr)
		r.email = "middle@example.invalid"
		if n != "other" {
			r.email = "zulu@example.invalid"
			r.localIdentity = localIdentity{person: "owner", address: r.email, workspaceID: "native-" + n, plan: "Business"}
			if n == "gamma" {
				r.plan = "Personal"
				r.workspace = "Not a business"
			}
		}
		p.cfg.Profiles[n] = pr
		p.reports[pr.ID] = r
	}
	p.cfg.AccountOpenings = map[string]config.AccountOpening{openingKey(p.groupKey("alpha")): {Mode: "preferred", Preferred: p.workspaceRef("alpha")}}
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	p.call = func(name, id string, args ...string) (any, error) {
		if len(args) != 4 || args[0] != "workspace" || args[1] != "label" || args[2] != name {
			t.Fatal(args)
		}
		return record{"name": name}, config.Update(func(c *config.Config) error {
			pr := c.Profiles[name]
			if id != pr.ID {
				t.Fatal(id, name)
			}
			pr.DisplayName = strings.TrimPrefix(args[3], "--clear")
			c.Profiles[name] = pr
			return nil
		})
	}
	return p
}

func TestRenameAndReorderByIdentity(t *testing.T) {
	p := orderedFixture(t)
	g := p.groupKey("alpha")
	key := func(k tea.KeyType) tea.Cmd { return p.key(tea.KeyMsg{Type: k}) }
	save := func(value string) {
		t.Helper()
		key(tea.KeyCtrlU)
		press(p, value)
		cmd := key(tea.KeyEnter)
		if cmd == nil {
			t.Fatal("rename", p.action, p.notice)
		}
		p.Update(cmd())
		if p.mode != "pick" || p.notice != "Saved" {
			t.Fatal(p.caption, p.notice)
		}
	}
	if !slices.Equal(p.list(), []string{"other", groupPrefix + g, "gamma", "beta", "alpha"}) {
		t.Fatal(p.list())
	}
	p.selectName("alpha")
	press(p, "e")
	view := ansi.Strip(p.View())
	if strings.Contains(view, "Preferred workspace") || strings.Contains(view, "Edit Workspace") || strings.Count(view, "Workspaces") != 1 || !strings.Contains(view, "apple (Business)") || strings.Count(view, "Personal") != 1 {
		t.Fatal(view)
	}
	key(tea.KeySpace)
	save("Ahead")
	if p.row != 0 || p.groupAtCursor() != g || !strings.Contains(p.View(), "Ahead") {
		t.Fatal("account cursor", p.row, p.caption)
	}
	key(tea.KeyEnter)
	save("zEBRA")
	if p.row != 1 || p.groupAtCursor() != g {
		t.Fatal("account cursor", p.row)
	}
	for _, mode := range []string{"full", "masked", "hidden"} {
		p.settings["email"] = mode
		label := p.workspaceLabel("alpha")
		if !strings.Contains(label, "zEBRA") || (strings.Contains(label, "zulu@") != (mode == "full")) || (strings.Contains(label, "@") != (mode != "hidden")) {
			t.Fatal(mode, label)
		}
	}
	press(p, "Zulu")
	key(tea.KeyEnter)
	if p.selected() != "alpha" {
		t.Fatal(p.selected())
	}
	press(p, "Workspace name")
	key(tea.KeySpace)
	save("!First")
	if p.selected() != "alpha" || !slices.Equal(p.names(), []string{"other", "gamma", "alpha", "beta"}) {
		t.Fatal("workspace cursor", p.selected(), p.names())
	}
	key(tea.KeyEsc)
	if p.choice != 2 || p.menu()[p.choice].value != "member/"+p.workspaceRef("alpha") || p.menu()[2].label != "!First (Business)" {
		t.Fatal("member lost", p.choice, p.menu())
	}
	key(tea.KeyUp)
	key(tea.KeySpace)
	press(p, "Workspace name")
	key(tea.KeyEnter)
	save("zzz Personal")
	if p.names()[1] != "gamma" || p.selected() != "gamma" {
		t.Fatal(p.names())
	}
	cfg, err := config.Load()
	if err != nil || cfg.Profiles["alpha"].DisplayName != "!First" || cfg.AccountNames[openingKey(g)] != "zEBRA" || cfg.AccountOpenings[openingKey(g)].Mode != "preferred" || cfg.DefaultProfile != "alpha" || p.reports["id-alpha"].email != "zulu@example.invalid" {
		t.Fatal("persistence or identity", err)
	}
}

func TestAddRemoveOrder(t *testing.T) {
	p := orderedFixture(t)
	mutate := func(action, n, group, plan, label string) {
		t.Helper()
		cfg := *p.cfg
		cfg.Profiles = maps.Clone(p.cfg.Profiles)
		id := "id-" + n
		if action == "remove" {
			delete(cfg.Profiles, n)
		} else {
			pr := config.Profile{ID: id, CodexHome: t.TempDir(), DisplayName: label}
			cfg.Profiles[n] = pr
			r := cached(pr)
			r.email = group + "@example.invalid"
			r.localIdentity = localIdentity{person: group, address: r.email, workspaceID: n, plan: plan}
			if group == "zulu" {
				r.person = "owner"
			}
			p.reports[id] = r
		}
		p.finish(result{cfg: &cfg, action: action, name: n, value: record{"id": id, "name": n}})
	}
	mutate("add", "new", "aaa", "Personal", "")
	if p.selected() != "new" || p.row != 0 {
		t.Fatal(p.list(), p.selected())
	}
	mutate("remove", "new", "", "", "")
	if p.selected() != "other" || p.row != 0 {
		t.Fatal(p.list(), p.selected())
	}
	mutate("import", "work", "zulu", "Business", "Bravo")
	if p.selected() != "work" || !slices.Equal(p.names(), []string{"other", "gamma", "beta", "work", "alpha"}) {
		t.Fatal(p.names(), p.selected())
	}
	mutate("remove", "work", "", "", "")
	if p.selected() != "alpha" || p.names()[1] != "gamma" {
		t.Fatal(p.names(), p.selected())
	}
	mutate("remove", "alpha", "", "", "")
	if p.selected() != "beta" {
		t.Fatal(p.selected())
	}
	mutate("remove", "beta", "", "", "")
	if p.focusGroup != "" || p.selected() != "gamma" {
		t.Fatal(p.focusGroup, p.selected())
	}
}

func TestOrderSelectorsAndUnicode(t *testing.T) {
	p := orderedFixture(t)
	p.cfg.LastWorkspace = p.workspaceRef("alpha")
	p.active = map[string]bool{p.workspaceRef("alpha"): true}
	for _, mode := range []string{"hidden", "masked", "full"} {
		p.settings["email"] = mode
		p.adminSetting("default")
		for j, n := range []string{"other", "gamma", "beta", "alpha"} {
			if p.choices[j].value != n {
				t.Fatal(mode, p.choices)
			}
		}
	}
	p.mode = ""
	p.selectName("beta")
	p.settings["selection"] = "highlight"
	for _, width := range []int{32, 48, 90, 152} {
		p.Update(tea.WindowSizeMsg{Width: width, Height: 33})
		p.editAccount()
		p.choices[1].label = "界é👩‍💻工作区"
		for j := range p.choices {
			p.choice = j
			rows := p.form(p.inks())
			for _, row := range rows {
				s := ansi.Strip(row)
				if lipgloss.Width(row) != p.w {
					t.Fatal(width, row)
				}
				if at := strings.LastIndex(s, "›"); at >= 0 && at != 1 && at != 1+indent {
					t.Fatal("indicator", width, s)
				}
			}
		}
		row := selectorRow("models", "界", "👩‍💻Á", p.w-3)
		if lipgloss.Width(row.text) > p.w-3 || !strings.HasPrefix(row.text, fit("界", valueColumn(p.w-3))) {
			t.Fatal(row)
		}
	}
}

func TestLateIdentityAndMonitorSelection(t *testing.T) {
	p := orderedFixture(t)
	cfg := *p.cfg
	cfg.Profiles = maps.Clone(cfg.Profiles)
	cfg.Profiles["new"] = config.Profile{ID: "new-id", CodexHome: t.TempDir(), DisplayName: "Personal"}
	p.finish(result{action: "import", cfg: &cfg, name: "new", value: record{"name": "new", "id": "new-id"}})
	if p.selected() != "new" {
		t.Fatal(p.selected())
	}
	r := p.reports["new-id"]
	r.email = "zulu@example.invalid"
	r.localIdentity = localIdentity{person: "owner", address: r.email, workspaceID: "late", plan: "Business"}
	p.Update(r)
	if p.selected() != "new" || p.memberName("new") != "Personal (Business)" || p.names()[1] != "gamma" {
		t.Fatal(p.selected(), p.names())
	}
	m := model{tab: 1, accountView: p}
	snap := monitor.Snapshot{Accounts: []monitor.Account{
		{Profile: "new", Email: "z***@example.invalid", LoggedIn: true, Plan: "team"},
		{Profile: "other", Email: "b***@example.invalid", LoggedIn: true, Plan: "plus"},
	}}
	m.setSnapshot(snap)
	if m.snapshot.Accounts[0].Profile != "other" || snap.Accounts[0].Profile != "new" {
		t.Fatal("monitor order")
	}
	m.cursor = 1
	snap.Accounts[0].Email = "a***@example.invalid"
	m.setSnapshot(snap)
	if m.cursor != 0 || m.snapshot.Accounts[0].Profile != "new" || strings.Contains(p.workspaceLabel("new"), "z•••@") {
		t.Fatal("stale login")
	}
	snap.Accounts[0] = monitor.Account{Profile: "new"}
	m.setSnapshot(snap)
	if p.reports["new-id"].email != "" || p.reports["new-id"].plan != "" {
		t.Fatal("logged out")
	}
}

func TestEditorHighlightAndHeadingHitTest(t *testing.T) {
	p := orderedFixture(t)
	p.selectName("alpha")
	p.settings["selection"] = "highlight"
	p.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	p.editAccount()
	click := func(word string) {
		t.Helper()
		for y, line := range strings.Split(ansi.Strip(p.View()), "\n") {
			if at := strings.Index(line, word); at >= 0 {
				p.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Y: y, X: lipgloss.Width(line[:at])})
				return
			}
		}
		t.Fatal(word)
	}
	click("Zulu")
	if p.selected() != "alpha" || !strings.HasPrefix(p.caption, "Edit Workspace") {
		t.Fatal(p.caption)
	}
	p.cancelForm()
	if p.choice != 3 {
		t.Fatal("workspace click", p.choice)
	}
	click("Workspaces")
	if p.choice != 3 {
		t.Fatal("heading selected")
	}
	for _, n := range []int{0, 1, 2, 3} {
		p.choice = n
		row := p.form(p.inks())[n+min(1, n)]
		if strings.Contains(row, "48;2;") || !strings.Contains(row, "›") || lipgloss.Width(row) != p.w {
			t.Fatal(row)
		}
		if n >= 2 && strings.Count(row, "38;2;") < 3 {
			t.Fatal("missing muted type", row)
		}
	}
	for _, s := range []string{"A", "B工作区", "é👩‍💻"} {
		i := p.inks()
		v := i.paint(i.active, s, 43)
		if !strings.Contains(v, fit(s, 43)) {
			t.Fatal("padding outside highlight", v)
		}
	}
}
