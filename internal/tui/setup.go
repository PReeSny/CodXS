package tui

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

type homeCandidate struct{ path, id string }
type setupState struct {
	missing, makeDefault bool
	homes                []homeCandidate
	selected             homeCandidate
}

func nativeReady() bool { _, err := codex.Find(); return err == nil }

// Presence is setup evidence only. Never parse tokens or contact Codex here.
func discoverHomes(cfg *config.Config) []homeCandidate {
	paths := []string{os.Getenv("CODEX_HOME")}
	if home, e := os.UserHomeDir(); e == nil {
		paths = append(paths, filepath.Join(home, ".codex"))
	}
	var homes []homeCandidate
	for _, path := range paths {
		if path == "" || strings.HasPrefix(path, "\\\\") {
			continue
		}
		h, e := config.NativePath(path)
		if e != nil || config.CheckUnique(cfg, "", h) != nil {
			continue
		}
		id, e := config.DirectoryID(h)
		if e != nil || len(homes) > 0 && homes[0].id == id {
			continue
		}
		for _, name := range []string{"auth.json", "config.toml", "history.jsonl", "session_index.jsonl"} {
			if f, err := os.Lstat(filepath.Join(h, name)); err == nil && f.Mode().IsRegular() && f.Size() > 0 {
				homes = append(homes, homeCandidate{h, id})
				break
			}
		}
	}
	return homes
}

func displayHome(h string) string {
	if home, e := os.UserHomeDir(); e == nil {
		if rel, e := filepath.Rel(home, h); e == nil && filepath.IsLocal(rel) {
			return filepath.Join("~", rel)
		}
	}
	return h
}

var nativeOptions = []option{{"", "Detect again", "detect"}, {"", "Select executable", "selectNative"}}

func (p *pane) welcomeMenu() (string, []option) {
	skip := option{"", "Skip for now", "skip"}
	if p.setup.missing {
		return "Codex CLI not found", append(nativeOptions, skip)
	}
	if len(p.setup.homes) > 0 {
		return "Existing Codex setup detected", []option{{"", "Import existing account", "found"}, {"", "Sign in with another account", "add"}, skip}
	}
	if p.cfg.SkipSetup {
		return "No accounts yet", []option{onboarding[0], onboarding[1], {"", "Detect existing setup", "rediscover"}}
	}
	return "No accounts yet", append(onboarding, skip)
}
func (p *pane) welcomeTop() int { return max(0, p.welcomeChoice-p.height()+1) }
func (p *pane) nativeMenu() {
	p.choices = nativeOptions
	p.begin("pick", "Codex CLI", "nativeMenu", "")
}
func (p *pane) repair(path string) tea.Cmd {
	p.working = "repair"
	return func() tea.Msg { return result{action: "repair", err: codex.Repair(path)} }
}

func (p *pane) chooseHome(refresh bool) tea.Cmd {
	if refresh {
		p.setup.homes = discoverHomes(p.cfg)
		p.welcomeChoice = 0
	}
	if len(p.setup.homes) == 0 {
		return p.do("import")
	}
	if len(p.setup.homes) == 1 && !refresh {
		h := p.setup.homes[0]
		return p.reviewHome(h.path, h.id)
	}
	p.choices = nil
	for j, h := range p.setup.homes {
		p.choices = append(p.choices, option{"", displayHome(h.path), fmt.Sprintf("home%d", j)})
	}
	p.choices = append(p.choices, option{"", "Choose another folder", "import"})
	p.begin("pick", "Choose Codex home", "chooseHome", "")
	return nil
}
func (p *pane) reviewHome(path, expected string) tea.Cmd {
	h, e := config.NativePath(path)
	id, err := config.DirectoryID(h)
	if e != nil || err != nil || expected != "" && expected != id || config.CheckUnique(p.cfg, "", h) != nil {
		p.notice = "Import failed · choose an accessible, unregistered Codex home"
		return nil
	}
	if p.mode == "input" {
		p.rememberForm()
	}
	p.first = "account-" + strings.ToLower(rand.Text()[:10])
	p.setup.selected = homeCandidate{h, id}
	p.setup.makeDefault = p.cfg.DefaultProfile == ""
	p.choices = []option{{"", displayHome(h), ""}, {"", "Your files will stay in place.", ""}}
	if p.setup.makeDefault {
		p.choices = append(p.choices, option{"", "[x] Set as default workspace", "toggleDefault"})
	}
	p.choices = append(p.choices, option{"", "Import", "confirm"}, option{"", "Cancel", "cancel"})
	p.begin("pick", "Import existing account?", "confirmImport", "")
	p.choice = len(p.choices) - 2
	p.formTop = max(0, p.choice-p.height()+1)
	return nil
}
func (p *pane) confirmChoice(v string) tea.Cmd {
	switch v {
	case "toggleDefault":
		p.setup.makeDefault = !p.setup.makeDefault
		p.choices[p.choice].label = map[bool]string{true: "[x]", false: "[ ]"}[p.setup.makeDefault] + " Set as default workspace"
	case "cancel":
		p.cancelForm()
	case "confirm":
		mode := "keep"
		if p.setup.makeDefault {
			mode = "default"
		}
		p.mode = ""
		p.parents = nil
		h := p.setup.selected
		p.setup.homes = nil
		p.welcomeChoice = 0
		return p.apply("import", "confirm-import", h.path, p.first, h.id, mode)
	}
	return nil
}
