package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestD03DocumentSelection(t *testing.T) {
	for _, action := range []string{"review", "recipient", "adminInfo", "confirmImport", "recipientInfo"} {
		t.Run(action, func(t *testing.T) {
			p := synthetic(t)
			resize := func(w, h int) { p.Update(tea.WindowSizeMsg{Width: w, Height: h}) }
			resize(120, 30)
			p.choices = []option{{"Source", "Equipe de desenvolvimento e operações – Plataforma Europa alpha", ""}}
			for i := 0; i < 11; i++ {
				p.choices = append(p.choices, option{"Rule", "Description", ""})
			}
			p.choices = append(p.choices, option{"", "Apply · Alpha", "prepend/alpha"}, option{"", "Compare · Beta", "diff/beta"}, option{"", "Apply · Beta", "prepend/beta"})
			p.begin("pick", "Review changes", action, "")
			p.move(1)
			p.move(1)
			check := func() {
				t.Helper()
				menu := p.menu()
				if p.choice >= len(menu) || menu[p.choice].value != "prepend/beta" || p.choice < p.formTop || p.choice >= p.formTop+p.height() {
					t.Fatalf("%dx%d choice=%d top=%d rows=%d", p.w, p.h, p.choice, p.formTop, len(menu))
				}
			}
			check()
			for _, size := range [][2]int{{80, 24}, {55, 11}, {100, 30}, {160, 45}, {80, 13}, {120, 30}} {
				resize(size[0], size[1])
				check()
			}
			if action == "review" {
				p.Update(tea.KeyMsg{Type: tea.KeyEnter})
				if p.mode != "confirm" || p.first != "beta" || !strings.Contains(p.action, "prepend") {
					t.Fatal(p.mode, p.first, p.action)
				}
				resize(80, 12)
				p.Update(tea.KeyMsg{Type: tea.KeyEsc})
				check()
				p.Update(tea.KeyMsg{Type: tea.KeyEnter})
				if p.mode != "confirm" || p.first != "beta" || !strings.Contains(p.action, "prepend") {
					t.Fatal("wrong action after returning", p.mode, p.action)
				}
			}
		})
	}
}
