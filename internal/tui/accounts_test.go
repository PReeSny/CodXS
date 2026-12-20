package tui

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAccountColumnsAndGroup(t *testing.T) {
	p := synthetic(t)
	const email = "alex@example.invalid"
	now := time.Unix(1700000000, 0)
	p.now = now
	for j, n := range []string{"alpha", "beta"} {
		p.reports[n] = report{id: n, auth: "Signed in", email: email, at: now, limits: []appserver.Quota{{
			Primary:   &appserver.Window{Used: 10 + j, Minutes: new(int64(300)), Reset: new(now.Unix() + 7200)},
			Secondary: &appserver.Window{Used: 50 + j, Minutes: new(int64(10080)), Reset: new(now.Unix() + 172800)},
		}}}
	}
	if len(p.list()) != 3 || !strings.Contains(ansi.Strip(p.View()), " · beta") {
		t.Fatal("email grouped identities")
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 60, Height: 13}, {Width: 90, Height: 23}, {Width: 169, Height: 44}} {
		p.Update(size)
		view := ansi.Strip(p.View())
		if strings.Contains(view, email) || !strings.Contains(view, "a•••@example.invalid") {
			t.Fatal("mask")
		}
		rows := strings.Split(view, "\n")
		find := func(word string) int {
			for i, r := range rows {
				if strings.Contains(r, word) {
					return i
				}
			}
			t.Fatalf("missing %q", word)
			return -1
		}
		at := find("a•••@example.invalid")
		if !strings.Contains(rows[at+1], "90%") || !strings.Contains(rows[at+1], "50%") || !strings.Contains(rows[at+2], "2h 00m") || !strings.Contains(rows[at+2], "2d 0h") {
			t.Fatal("limits or reset times not horizontal", view)
		}
		if lipgloss.Width(rows[at]) != size.Width {
			t.Fatal("misaligned block")
		}

	}
	for _, n := range []string{"alpha", "beta"} {
		r := p.reports[n]
		r.localIdentity = localIdentity{person: "subject", workspaceID: n, address: email}
		p.reports[n] = r
	}
	p.settings["email"] = "full"
	if strings.Count(ansi.Strip(p.View()), email) != 1 {
		t.Fatal("duplicate group email")
	}
	p.settings["email"] = "hidden"
	if strings.Contains(p.View(), "@") {
		t.Fatal("email exposed")
	}
	if len(p.list()) != 4 || p.focusGroup != "" || !strings.Contains(p.View(), "[2]") {
		t.Fatal("expected visible children without focus")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	view := ansi.Strip(p.View())
	if p.focusGroup == "" || p.selected() != "alpha" {
		t.Fatal("Enter did not focus first workspace")
	}
	if strings.Count(view, "│") < 6 {
		t.Fatal("missing hierarchy", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "90%") && (!strings.Contains(line, "│") || !strings.Contains(line, "50%")) {
			t.Fatal("misaligned grouped limits", line)
		}
	}
	p.selectName("beta")
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.selected() != "" || len(p.list()) != 4 || p.focusGroup != "" {
		t.Fatal("lost expansion on Escape")
	}
	p.key(tea.KeyMsg{Type: tea.KeySpace})
	if len(p.list()) != 4 || p.focusGroup == "" || p.selected() != "alpha" {
		t.Fatal("Space did not restore group focus")
	}
	x, y := p.origin()
	click := func(name string) {
		for j, line := range strings.Split(ansi.Strip(p.View()), "\n") {
			if strings.Contains(line, name) {
				p.Update(tea.MouseMsg{X: x + 5, Y: j, Button: tea.MouseButtonLeft})
				return
			}
		}
		t.Fatal("missing row", name, y)
	}
	click("beta")
	if p.selected() != "beta" {
		t.Fatal("wrong workspace")
	}
	press(p, "E")
	if p.target != "beta" || p.action != "editProfile" {
		t.Fatal("edit")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	click("gamma")
	if p.selected() != "beta" {
		t.Fatal("outside click escaped focus")
	}
	click("[2]")
	if p.focusGroup == "" {
		t.Fatal("header click escaped focus")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	p.Update(tea.MouseMsg{X: x + 1, Y: func() int {
		for j, line := range strings.Split(ansi.Strip(p.View()), "\n") {
			if strings.Contains(line, "[2]") {
				return j
			}
		}
		return -1
	}(), Button: tea.MouseButtonLeft})
	if len(p.list()) != 4 || p.focusGroup == "" {
		t.Fatal("mouse must enter the group")
	}
	click("alpha")
	if p.selected() != "alpha" {
		t.Fatal("mouse expand")
	}
}
func TestSharingMenu(t *testing.T) {
	p := synthetic(t)
	p.do("sharedMenu")
	if p.section != 3 || !p.focused || p.mode != "" {
		t.Fatal("menu")
	}
	p.cfg.Sharing = &config.Sharing{}
	p.moveField(1)
	p.key(tea.KeyMsg{Type: tea.KeyEnter})
	if p.action != "source" || len(p.choices) != 4 {
		t.Fatal("source picker")
	}
	p.choice = 1
	p.call = func(n, id string, a ...string) (any, error) {
		if n != "beta" || id != "beta" || strings.Join(a, " ") != "sharing source beta" {
			t.Fatal(n, id, a)
		}
		return nil, nil
	}
	cmd := p.submit()
	cmd()
	p.working = ""
	p.cfg.Sharing.SourceID = "beta"
	p.cfg.Sharing.Skills = true
	p.showReview(record{"source": "beta", "source_id": "beta", "profiles": record{"alpha": record{"id": "alpha"}, "gamma": record{"id": "gamma"}}, "enabled": true, "mcp": false, "skills": true, "targets": []string{"alpha", "gamma"}, "review": "abc", "added": []string{"skills/demo"}})
	if cmd := p.submit(); cmd != nil || p.mode != "confirm" {
		t.Fatal("approval skipped")
	}
}

func TestNativeWorkspaceClaims(t *testing.T) {
	token := func(user, space string) string {
		payload := `{"email":"sample@example.invalid","email_verified":true,"https://api.openai.com/auth":{"chatgpt_user_id":"` + user + `","chatgpt_account_id":"` + space + `","chatgpt_plan_type":"team"}}`
		return "a." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".b"
	}
	a, b, c := token("A", "One"), token("A", "Two"), token("B", "Two")
	if identityFromTokens(a, b, "Two").person != "" || identityFromTokens(c, b, "Two").person != "" {
		t.Fatal("ambiguous tokens")
	}
	p := synthetic(t)
	add := func(n, tok, space string) {
		id := identityFromTokens(tok, tok, space)
		p.Update(report{id: n, localIdentity: id, email: id.address, workspace: id.plan})
	}
	p.selectName("beta")
	add("alpha", a, "One")
	add("beta", c, "Two")
	if len(p.list()) != 3 {
		t.Fatal("different users grouped")
	}
	add("beta", b, "Two")
	if len(p.list()) != 4 || p.groupAtCursor() != p.groupKey("beta") {
		t.Fatal("expected expanded parent")
	}
	add("gamma", a, "One")
	if len(p.list()) != 3 || !strings.Contains(p.View(), "Duplicate") {
		t.Fatal("duplicate silently combined")
	}
}
func TestInheritedLaunchPolicy(t *testing.T) {
	home := t.TempDir()
	pr := config.Profile{CodexHome: home, ID: "example"}
	if v, _, _ := cached(pr).policies(false); v != "Unknown" {
		t.Fatal(v)
	}
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	text := "sandbox_mode='danger-full-access'\napproval_policy='never'\nmodel='inherited'\n"
	write(text)
	r := cached(pr)
	if v, s, a := r.policies(false); v != "On · TOML" || s != "danger-full-access" || a != "never" || r.model != "inherited" {
		t.Fatal(v, s, a)
	}
	write(text + "profile='work'\n[profiles.work]\nsandbox_mode='read-only'\napproval_policy='on-request'\nmodel='work'\nmodel_reasoning_effort='high'")
	r = cached(pr)
	if v, s, a := r.policies(false); v != "Off · TOML" || s != "read-only" || a != "on-request" || r.effort != "high" || r.model != "work" {
		t.Fatal(v, s, a)
	}
	if v, s, a := r.policies(true); v != "On · CodXS" || s != "danger-full-access" || a != "never" {
		t.Fatal(v, s, a)
	}
}

// Run the real Bubble Tea Exec callback with a local launch stub.
type openingHarness struct {
	*pane
	done result
}

func (h *openingHarness) Init() tea.Cmd { return h.key(tea.KeyMsg{Type: tea.KeyEnter}) }
func (h *openingHarness) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if r, ok := msg.(result); ok {
		h.done = r
		h.finish(r)
		return h, tea.Quit
	}
	return h, nil
}
func TestAccountOpening(t *testing.T) {
	p := synthetic(t)
	for n, pr := range p.cfg.Profiles {
		pr.CodexHome = t.TempDir()
		p.cfg.Profiles[n] = pr
		r := cached(pr)
		if n != "gamma" {
			r.localIdentity = localIdentity{person: "user", workspaceID: n, address: "demo@example.invalid"}
			r.email = r.address
		}
		p.reports[pr.ID] = r
	}
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	g := p.groupKey("alpha")
	enter := func() tea.Cmd { return p.key(tea.KeyMsg{Type: tea.KeyEnter}) }
	if enter() != nil || p.selected() != "alpha" {
		t.Fatal("Ask must wait for a choice")
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	legacy := config.AccountOpening{Mode: "preferred", Preferred: p.workspaceRef("beta")}
	p.cfg.AccountOpenings = map[string]config.AccountOpening{openingKey(g): legacy}
	if err := config.Save(p.cfg); err != nil {
		t.Fatal(err)
	}
	launch := func(want string, fail bool) {
		t.Helper()
		if p.focusGroup == "" {
			enter()
		}
		if p.selected() != want {
			t.Fatal("selection", p.selected(), want)
		}
		got := ""
		p.launch = func(n, id string, _ config.Preferences, isolated bool) error {
			if n == id && isolated {
				got = n
				if !fail {
					return recordOpening(g, p.workspaceRef(n), time.Now().UnixNano())
				}
			}
			if fail {
				return errors.New("failed")
			}
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		h := &openingHarness{pane: p}
		_, err := tea.NewProgram(h, tea.WithoutRenderer(), tea.WithInput(strings.NewReader("")), tea.WithOutput(io.Discard), tea.WithContext(ctx), tea.WithoutSignalHandler()).Run()
		if err != nil || got != want || (h.done.err != nil) != fail {
			t.Fatal(got, want, err, h.done.err)
		}
	}
	enter()
	p.selectName("beta")
	launch("beta", false)
	p.selectName("alpha")
	launch("alpha", false)
	p.selectName("beta")
	launch("beta", true)
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.AccountOpenings[openingKey(g)]
	if got.Mode != legacy.Mode || got.Preferred != legacy.Preferred || got.Last != p.workspaceRef("alpha") || cfg.DefaultProfile != "alpha" {
		t.Fatal(got)
	}

}

func TestAccountRefinement(t *testing.T) {
	p := synthetic(t)
	p.settings["bars"] = "classic"
	for _, n := range []string{"alpha", "beta"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Team"
		p.cfg.Profiles[n] = pr
		p.reports[n] = report{limits: []appserver.Quota{{Primary: &appserver.Window{Minutes: new(int64(300)), Used: 10}, Secondary: &appserver.Window{Minutes: new(int64(10080)), Used: 50}}}}
	}
	p.selectName("alpha")
	p.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	if p.w != 88 || strings.Contains(p.View(), "48;2;") {
		t.Fatal("frame or selection")
	}
	if !strings.Contains(ansi.Strip(p.View()), "Team  [2]") {
		t.Fatal("count")
	}
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, size := range []tea.WindowSizeMsg{{Width: 120, Height: 35}, {Width: 76, Height: 20}, {Width: 48, Height: 14}} {
		p.Update(size)
		rows := strings.Split(ansi.Strip(p.View()), "\n")
		parent, child, col := -1, -1, -1
		for _, line := range rows {
			if lipgloss.Width(line) != size.Width {
				t.Fatal("width", line)
			}
			if j := strings.Index(line, "Team"); j >= 0 {
				parent = lipgloss.Width(line[:j])
			}
			if j := strings.Index(line, "alpha"); j >= 0 {
				child = lipgloss.Width(line[:j])
			}
			if j := strings.Index(line, "90%"); j >= 0 {
				x := lipgloss.Width(line[:j])
				if !strings.Contains(line, "50%") || col >= 0 && col != x || strings.ContainsAny(line, "█░■") {
					t.Fatal("limits", line)
				}
				col = x
			}
		}
		if parent < 0 || child-parent != 6 || col < 0 {
			t.Fatal(parent, child, col)
		}
	}
	p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.groupAtCursor() != "Team" || p.focusGroup != "" || p.selected() != "" {
		t.Fatal("focus return")
	}
}

func TestAccountFocusContrast(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	p := synthetic(t)
	p.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	for _, n := range p.names() {
		pr := p.cfg.Profiles[n]
		if n != "gamma" {
			pr.Group = "Studio"
		}
		p.cfg.Profiles[n] = pr
		p.reports[n] = report{id: n, at: p.now, limits: []appserver.Quota{{
			Primary:   &appserver.Window{Used: 25, Minutes: new(int64(300)), Reset: new(p.now.Unix() + 3600)},
			Secondary: &appserver.Window{Used: 50, Minutes: new(int64(10080)), Reset: new(p.now.Unix() + 7200)},
		}}}
	}
	p.cfg.LastWorkspace = p.workspaceRef("gamma")
	p.active = map[string]bool{p.cfg.LastWorkspace: true}
	check := func(want string) {
		t.Helper()
		items := p.list()
		if len(items) != 4 || items[p.row] != want {
			t.Fatalf("expected focus on %q, got %q in %q", want, items[p.row], items)
		}
		i := p.inks()
		_, rows := p.accountTable(i)
		layout := p.accountLayout(items)
		if len(layout) != len(items) {
			t.Fatal("expected all workspaces visible")
		}
		for _, b := range layout {
			n := items[b.idx]
			block := strings.Join(rows[b.y:b.y+b.h], "\n")
			plain := ansi.Strip(block)
			if n == "gamma" && !strings.Contains(plain, "Last used  Running") {
				t.Fatal("missing indicators", plain)
			}
			if !strings.HasPrefix(n, groupPrefix) && (!strings.Contains(plain, "75%") || !strings.Contains(plain, "2h 00m")) {
				t.Fatal("missing limits", plain)
			}
			for _, span := range strings.Split(block, "\x1b[0m") {
				span = strings.TrimPrefix(span, "\n")
				s := ansi.Strip(span)
				if strings.TrimSpace(s) == "" {
					continue
				}
				dim := span+"\x1b[0m" == p.dim(i).Render(s)
				if dim == (n == want) {
					t.Fatalf("focus %q, unexpected contrast on %q: %q", want, n, span)
				}
			}
		}
	}
	for _, bg := range []backdrop{dark, light} {
		p.backdrop = bg
		p.selectName("gamma")
		check("gamma")
		p.selectName("alpha")
		group := groupPrefix + p.groupKey("alpha")
		check(group)
		for _, key := range []tea.KeyType{tea.KeyEnter, tea.KeySpace} {
			p.key(tea.KeyMsg{Type: key})
			check("alpha")
			p.key(tea.KeyMsg{Type: tea.KeyDown})
			check("beta")
			p.key(tea.KeyMsg{Type: tea.KeyEsc})
			check(group)
		}
	}
}
