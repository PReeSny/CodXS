package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/sharedmcp"
	tea "github.com/charmbracelet/bubbletea"
)

func TestWorkspaceSkillCommands(t *testing.T) {
	p := synthetic(t)
	p.section = 1
	var args []string
	p.call = func(name, id string, a ...string) (any, error) {
		args = slices.Clone(a)
		if a[0] == "skills" && a[1] == "diagnose" {
			return record{"skills": []string{"demo"}, "profiles": record{"alpha": record{"skills": sharedmcp.SkillPlan{Conflicts: []string{"demo"}}}}}, nil
		}
		return record{"pending": []string{"alpha"}}, nil
	}
	cmd := p.key(tea.KeyMsg{Type: tea.KeyF2})
	p.Update(cmd())
	if !p.skills || p.selected() != "demo" || !strings.Contains(p.View(), "Local conflict") {
		t.Fatal("skills catalog")
	}
	p.key(tea.KeyMsg{Type: tea.KeyF4})
	press(p, "e")
	press(p, "folder")
	cmd = p.submit()
	p.Update(cmd())
	if !slices.Equal(args, []string{"--dry-run", "skills", "edit", "demo", "folder"}) || !strings.Contains(p.notice, "no writes") {
		t.Fatal(args, p.notice)
	}
	p.key(tea.KeyMsg{Type: tea.KeyF6})
	if p.mode != "confirm" {
		t.Fatal("rollback without confirmation")
	}
}
