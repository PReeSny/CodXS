package tui

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/PReeSny/codxs/internal/appserver"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestClassicAccountsSnapshot(t *testing.T) {
	// Expanded and focused accounts at three terminal sizes.
	t.Setenv("TERM", "xterm-256color")
	p := synthetic(t)
	p.settings["bars"] = "classic"
	p.now = time.Unix(1700000000, 0)
	for _, n := range p.names() {
		pr := p.cfg.Profiles[n]
		if n != "gamma" {
			pr.Group = "Studio"
		}
		p.cfg.Profiles[n] = pr
		p.reports[n] = report{id: n, at: p.now, workspace: n, limits: []appserver.Quota{{Primary: &appserver.Window{Used: 21, Minutes: new(int64(300)), Reset: new(int64(1700003600))}, Secondary: &appserver.Window{Used: 51, Minutes: new(int64(10080)), Reset: new(int64(1700200000))}}}}
	}
	p.selectName("alpha")
	plain := sha256.New()
	h := sha256.New()
	for _, size := range []tea.WindowSizeMsg{{Width: 65, Height: 16}, {Width: 120, Height: 35}, {Width: 160, Height: 45}} {
		p.Update(size)
		for _, key := range []tea.KeyType{tea.KeySpace, tea.KeyEsc, tea.KeyEnter, tea.KeyEsc} {
			fmt.Fprint(plain, ansi.Strip(p.View()))
			fmt.Fprint(h, p.View())
			before := p.focusGroup
			p.Update(tea.KeyMsg{Type: key})
			if before == p.focusGroup || len(p.list()) != 4 {
				t.Fatal("focus or visibility")
			}
		}
	}
	if got := fmt.Sprintf("%x", plain.Sum(nil)); got != "c8ee92998b7620ccdcc6abe3c763adf9bf5a2422027b683ca653197a37e06c16" {
		t.Fatal("account layout changed", got)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "3eec983e0c7569c88c8167a7cc9fff750c20d4367d9d8321190a33d7742ce97d" {
		t.Fatal(got)
	}
}
