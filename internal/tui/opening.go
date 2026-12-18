package tui

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode"

	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

func openingKey(value string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(value)))
}

// Pin both registration and native workspace, even across registration renames.
func (p *pane) workspaceRef(n string) string {
	id := p.cfg.Profiles[n].ID
	return openingKey(id + "\x00" + p.reports[id].workspaceID)
}

func (p *pane) openAccount() tea.Cmd {
	p.focusWorkspaces(p.groupAtCursor())
	return nil
}

// Keep display names independent of registration names, routing and legacy opening preferences.
func (p *pane) accountKey(n string) string {
	if g := p.groupKey(n); g != "" {
		return openingKey(g)
	}
	return openingKey("registration\x00" + p.cfg.Profiles[n].ID)
}

func (p *pane) currentAccountKey() string {
	if g := p.groupAtCursor(); g != "" {
		return openingKey(g)
	}
	return p.accountKey(p.selected())
}

func (p *pane) saveAccountName(value string) tea.Cmd {
	key := p.first
	if key != p.currentAccountKey() {
		p.notice = "Account changed · select again"
		return nil
	}
	if len(value) > 96 || strings.Contains(value, "@") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		p.notice = "Use a name without @ or control characters (maximum 96 bytes)"
		return nil
	}
	n := p.selected()
	if n == "" {
		members := p.accountGroups(p.names())[p.groupAtCursor()]
		if len(members) == 0 {
			p.notice = "Account changed · select again"
			return nil
		}
		n = members[0]
	}
	pr := p.cfg.Profiles[n]
	p.mode, p.working = "", "accountName"
	return func() tea.Msg {
		m := result{action: "accountName", name: key, value: value}
		m.err = config.Update(func(c *config.Config) error {
			if current, ok := c.Profiles[n]; !ok || current.ID != pr.ID || current.Group != pr.Group {
				return fmt.Errorf("account changed")
			}
			if value == "" {
				delete(c.AccountNames, key)
			} else {
				if c.AccountNames == nil {
					c.AccountNames = make(map[string]string)
				}
				c.AccountNames[key] = value
			}
			return nil
		})
		return m
	}
}
