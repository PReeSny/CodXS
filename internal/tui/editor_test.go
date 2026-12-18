package tui

import (
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestEditorBackLink(t *testing.T) {
	p := synthetic(t)
	p.editAccount()
	for i := 0; i < 3; i++ {
		if !strings.HasPrefix(p.caption, "Edit Account") || len(p.parents) != 0 {
			t.Fatalf("account depth %d, caption %q", len(p.parents), p.caption)
		}
		press(p, "alpha")
		p.key(tea.KeyMsg{Type: tea.KeySpace})
		if !strings.HasPrefix(p.caption, "Edit Workspace") || len(p.parents) != 1 {
			t.Fatal(p.caption, len(p.parents))
		}
		press(p, "Edit Account")
		if len(p.menu()) == 0 {
			p.key(tea.KeyMsg{Type: tea.KeyEsc})
		} else {
			p.key(tea.KeyMsg{Type: tea.KeyEnter})
		}
		if len(p.parents) != 0 {
			t.Fatalf("loop depth %d, caption %q", len(p.parents), p.caption)
		}
		p.key(tea.KeyMsg{Type: tea.KeyCtrlU})
	}
	p.key(tea.KeyMsg{Type: tea.KeyEsc})
	if p.mode != "" {
		t.Fatal("not back at Accounts")
	}
}

func TestEditorGroupHistory(t *testing.T) {
	p := synthetic(t)
	for _, n := range []string{"alpha", "beta"} {
		pr := p.cfg.Profiles[n]
		pr.Group = "Team"
		p.cfg.Profiles[n] = pr
	}
	key := func(k tea.KeyType) { p.key(tea.KeyMsg{Type: k}) }
	p.query = "Team"
	press(p, "/")
	press(p, "missing")
	key(tea.KeyEsc)
	if p.query != "Team" || p.groupAtCursor() == "" {
		t.Fatal("search lost", p.query)
	}
	press(p, "e")
	press(p, "a")
	key(tea.KeyDown)
	key(tea.KeyDown)
	key(tea.KeyEnter)
	if p.selected() != "beta" || p.focusGroup == "" {
		t.Fatal(p.selected(), p.caption)
	}
	key(tea.KeyEsc)
	if p.choice != 2 || string(p.edit) != "a" || p.query != "Team" || p.focusGroup != "" {
		t.Fatal("member selection lost", p.choice, p.query)
	}
	key(tea.KeyEsc)
	key(tea.KeySpace)
	p.selectName("beta")
	press(p, "e")
	if !strings.HasPrefix(p.caption, "Edit Workspace") || strings.Contains(p.View(), "Edit Account") {
		t.Fatal(p.caption)
	}
	key(tea.KeyEsc)
	if p.selected() != "beta" {
		t.Fatal("workspace lost")
	}
	key(tea.KeyEsc)
	if p.query != "Team" || p.groupAtCursor() == "" {
		t.Fatal("group filter lost")
	}
}

func TestEditorMouseAndArrows(t *testing.T) {
	for _, width := range []int{48, 144} {
		p := synthetic(t)
		p.Update(tea.WindowSizeMsg{Width: width, Height: 35})
		for n, pr := range p.cfg.Profiles {
			pr.CodexHome = t.TempDir()
			p.cfg.Profiles[n] = pr
			p.reports[n] = cached(pr)
		}
		if err := config.Save(p.cfg); err != nil {
			t.Fatal(err)
		}
		p.editAccount()
		click := func(label, target string) tea.Cmd {
			t.Helper()
			for y, row := range strings.Split(ansi.Strip(p.View()), "\n") {
				if strings.Contains(row, label) {
					x := strings.LastIndex(row, target)
					if x < 0 {
						t.Fatal(row)
					}
					_, cmd := p.Update(tea.MouseMsg{X: lipgloss.Width(row[:x]), Y: y, Button: tea.MouseButtonLeft})
					return cmd
				}
			}
			t.Fatal(label)
			return nil
		}
		click("Workspaces", "Workspaces")
		if p.caption != "Edit Account" {
			t.Fatal("heading activated")
		}
		click("alpha", "·")
		if !strings.HasPrefix(p.caption, "Edit Workspace") {
			t.Fatal(p.caption)
		}
		click("Workspace name", "Workspace name")
		if p.action != "label" {
			t.Fatal("name missed")
		}
		p.cancelForm()
		if strings.Contains(p.View(), "Default workspace") {
			t.Fatal("default in editor")
		}
		click("Remove workspace", "Remove workspace")
		if p.mode != "confirm" || p.action != "remove" {
			t.Fatal("confirmation missing")
		}
	}
}

func TestExplicitWorkspaceChoices(t *testing.T) {
	for _, accept := range []tea.KeyType{tea.KeySpace, tea.KeyEnter} {
		for idx, action := range []string{"label", "accountName"} {
			p := synthetic(t)

			p.editWorkspace()
			p.choice = idx
			for _, key := range []tea.KeyType{tea.KeyLeft, tea.KeyRight, tea.KeyTab, accept, tea.KeyDown, tea.KeyRight} {
				if p.key(tea.KeyMsg{Type: key}) != nil {
					t.Fatal("premature write", action)
				}
			}
			if p.action != action {
				t.Fatal(p.action, action)
			}
			p.cancelForm()
			if p.action != "editProfile" || p.choice != idx {
				t.Fatal(p.action, p.choice)
			}
		}
	}
}

func TestFrameAndMenuHitArea(t *testing.T) {
	p := synthetic(t)
	for _, style := range []string{"highlight", "classic", "arrow", "underline"} {
		p.settings["selection"] = style
		for _, size := range []tea.WindowSizeMsg{{Width: 48, Height: 18}, {Width: 155, Height: 41}} {
			p.Update(size)
			p.editAccount()
			x, y := p.origin()
			lines := strings.Split(ansi.Strip(p.View()), "\n")
			if strings.Index(lines[y], "CodXS") != x+3 || strings.Index(lines[y+1], "Edit Account") != x+3 || strings.Index(lines[y+p.h-1], "Select") != x+3 || strings.Contains(p.View(), "48;2;") {
				t.Fatal(size, style)
			}
			for row, line := range lines {
				at := strings.Index(line, "alpha")
				if at < 0 {
					continue
				}
				p.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: x + p.w - 1, Y: row})
				if p.caption != "Edit Account" || p.choice != 0 {
					t.Fatal("blank space activated a control")
				}
				p.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: lipgloss.Width(line[:at]), Y: row})
			}
			if !strings.HasPrefix(p.caption, "Edit Workspace") || p.selected() != "alpha" {
				t.Fatal(p.caption)
			}
			p.cancelForm()
			p.cancelForm()
		}
	}
}

// Compare absolute terminal cells across routes, independently of their row counts.
func TestFixedFrameAcrossRoutes(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 108, Height: 31}, {Width: 49, Height: 13}, {Width: 156, Height: 45}} {
		p := synthetic(t)
		for _, n := range []string{"alpha", "beta"} {
			pr := p.cfg.Profiles[n]
			pr.Group = "A group"
			p.cfg.Profiles[n] = pr
		}
		p.selectName(groupPrefix + "A group")
		p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true}
		p.Update(size)
		x, y := p.origin()
		w, h := p.w, p.h
		var tabs int
		check := func(first string) []string {
			t.Helper()
			rows := strings.Split(ansi.Strip(p.View()), "\n")
			if len(rows) != size.Height {
				t.Fatal(size, len(rows))
			}
			for j, row := range rows {
				if lipgloss.Width(row) != size.Width || strings.TrimSpace(ansi.Truncate(row, x, "")) != "" || strings.TrimSpace(ansi.TruncateLeft(row, x+w, "")) != "" {
					t.Fatal(size, j, row)
				}
				if (j < y || j >= y+h) && strings.TrimSpace(row) != "" {
					t.Fatal("escaped frame", j, row)
				}
			}
			if tabs == 0 {
				tabs = strings.Index(rows[y], "Accounts")
			}
			if strings.Index(rows[y], "CodXS") != x+3 || strings.Index(rows[y], "Accounts") != tabs || strings.Index(rows[y], "Settings") != x+w-8 {
				t.Fatal(first, rows[y])
			}
			footer := rows[y+h-1]
			if len(footer)-len(strings.TrimLeft(footer, " ")) != x+3 {
				t.Fatal(first, footer)
			}
			body := rows[y+3]
			if !strings.HasPrefix(ansi.TruncateLeft(body, x+3, ""), first) {
				t.Fatal(first, body)
			}
			return rows
		}
		check("A group")
		for _, name := range []string{"extra1", "extra2", "extra3", "extra4", "extra5"} {
			p.cfg.Profiles[name] = config.Profile{ID: name}
		}
		p.Update(size)
		check("A group")
		press(p, "e")
		rows := check("Account name")
		if strings.ContainsAny(rows[y+4], "›·") || !strings.Contains(rows[y+4], "Workspaces") {
			t.Fatal(rows[y+4])
		}
		if strings.Index(rows[y+5], "·") != x+4 || strings.Count(rows[y+5], "·") != 1 {
			t.Fatal(rows[y+5])
		}
		p.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: x + 4, Y: y + 5})
		check("Workspace name")
		if strings.Contains(p.View(), "Default workspace") {
			t.Fatal("default in workspace editor")
		}
		for range 2 {
			p.Update(tea.KeyMsg{Type: tea.KeyEsc})
		}
		check("A group")
		p.Update(tea.KeyMsg{Type: tea.KeyTab})
		check("Shared Resources")
		p.changeSharing("recipients")
		check("Source")
		p.showReview(record{"source": "alpha", "mcp": true})
		check("Source")
		p.cancelForm()
		p.changeSetting("email")
		check("Masked")
	}
}
