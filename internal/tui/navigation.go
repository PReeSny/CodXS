package tui

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Keep only navigation state. Never restore a stale registry or report.
type formState struct {
	registration, item                                                         string
	mode, caption, action, notice, target, group, focus, query, first, setting string
	choice, cursor, section, field, formTop                                    int
	focused                                                                    bool
	choices                                                                    []option
	edit                                                                       []rune
}

func (p *pane) rememberForm() {
	item := ""
	if p.mode == "pick" {
		if menu := p.menu(); p.choice < len(menu) {
			item = menu[p.choice].value
		}
	}
	p.parents = append(p.parents, formState{
		registration: p.cfg.Profiles[p.target].ID, item: item,
		mode: p.mode, caption: p.caption, action: p.action, notice: p.notice, target: p.target, group: p.targetGroup, focus: p.focusGroup, query: p.query, first: p.first, setting: p.settingKey,
		choice: p.choice, formTop: p.formTop, cursor: p.cursor, section: p.section, choices: p.choices, edit: slices.Clone(p.edit), field: p.field, focused: p.focused})
}

func (p *pane) cancelForm() {
	p.mode, p.notice = "", ""
	if len(p.parents) == 0 {
		return
	}
	i := len(p.parents) - 1
	f := p.parents[i]
	p.parents = p.parents[:i]
	if p.section != f.section {
		p.parents = nil
		return
	}
	if f.focus == "" && p.focusGroup != "" {
		p.leaveAccount()
	}
	p.query = f.query
	p.selectName(f.target)
	if f.section == 0 && (f.registration != "" || f.group != "") {
		name := groupPrefix + f.group
		if f.registration != "" {
			name = p.byID(f.registration)
			if name == "" {
				p.parents = nil
				p.notice = "Workspace changed · reload"
				return
			}
			f.target = name
		}
		if !slices.Contains(p.list(), name) {
			p.query = ""
		}
		p.selectName(name)
	}
	p.field, p.focused = f.field, f.focused
	if p.selected() != f.target || p.groupAtCursor() != f.group {
		p.parents = nil
		p.notice = "Selection changed · select again"
		return
	}
	p.mode, p.caption, p.action, p.notice = f.mode, f.caption, f.action, f.notice
	p.targetID = f.registration
	p.target, p.targetGroup, p.first, p.settingKey = f.target, f.group, f.first, f.setting
	p.choices = f.choices
	if f.action == "editProfile" && len(f.choices) > 0 {
		switch f.choices[0].value {
		case "accountName":
			p.editAccount()
		case "label":
			p.editWorkspace()
		}
	}
	p.cursor, p.edit, p.formTop = f.cursor, f.edit, f.formTop
	menu := p.menu()
	if f.action == "editProfile" && f.item != "" {
		find := func(o option) bool { return o.value == f.item }
		if !slices.ContainsFunc(menu, find) && slices.ContainsFunc(p.choices, find) {
			p.edit, p.cursor = nil, 0
			menu = p.menu()
		}
		if at := slices.IndexFunc(menu, find); at >= 0 {
			f.choice = at
		}
	}
	p.choice = min(f.choice, max(0, len(menu)-1))
	if p.document() && f.item != "" {
		p.focusDocumentItem(menu, f.item)
	}
}

// Wrapped descriptions change row indices. Anchor the action and its
// destination by value and scroll only enough to keep that row visible.
func (p *pane) focusDocumentItem(menu []option, value string) {
	if at := slices.IndexFunc(menu, func(o option) bool { return o.value == value }); at >= 0 {
		p.choice = at
		p.formTop = min(at, max(p.formTop, at-p.height()+1))
	} else {
		p.choice = len(menu)
	}
}

func (p *pane) adminSetting(key string) tea.Cmd {
	p.adminName, p.adminID = "", ""
	switch key {
	case "diagnostics":
		return p.apply("admin", "doctor")
	case "installation":
		return p.apply("admin", "capabilities")
	}
	p.choices = nil
	for _, n := range p.orderedNames() {
		label := p.workspaceLabel(n)
		if n == p.cfg.DefaultProfile {
			label += " · default"
		}
		p.choices = append(p.choices, option{"", label, n})
	}
	if key == "default" {
		p.choices = append(p.choices, option{"", "Clear default workspace", "--clear"})
	}
	p.begin("pick", settingNames[key], "adminTarget", "")
	return nil
}

func (p *pane) adminTarget(n string) tea.Cmd {
	if n == "--clear" && p.settingKey == "default" {
		n = p.cfg.DefaultProfile
		p.adminName, p.adminID = n, p.cfg.Profiles[n].ID
		if p.adminID == "" {
			return nil
		}
		return p.apply("adminChange", "default", "--clear")
	}
	p.adminName, p.adminID = n, p.cfg.Profiles[n].ID
	if p.adminID == "" {
		p.notice = "Select the workspace again"
		return nil
	}
	switch p.settingKey {
	case "default":
		return p.apply("adminChange", "default", n)
	case "instances":
		return p.apply("admin", "instances", n)
	case "daemon":
		return p.apply("admin", "daemon", "status", n)
	}
	return nil
}

func (p *pane) finishAdmin(m result) tea.Cmd {
	if m.err != nil {
		p.notice = "Could not read or update " + settingNames[p.settingKey] + " · check workspace and installation"
		return nil
	}
	if m.cfg != nil {
		p.cfg = m.cfg
	}
	if p.settingKey == "default" {
		p.notice = "Default workspace updated"
		return nil
	}
	d, _ := m.value.(record)
	p.choices = nil
	if m.action == "adminChange" && len(p.parents) > 0 {
		p.parents = p.parents[:len(p.parents)-1]
	}
	info := func(label string, v any) { p.choices = append(p.choices, option{label, fmt.Sprint(v), ""}) }
	switch p.settingKey {
	case "installation":
		info("CodXS", d["version"])
		info("Platform", runtime.GOOS+" / "+runtime.GOARCH)
		if path, err := os.Executable(); err == nil && p.settings["paths"] == "show" {
			info("Executable", path)
		}
	case "diagnostics":
		info("Registered workspaces", d["profiles"])
		info("Workspace folders", map[bool]string{true: "All accessible", false: "Check access"}[d["directory_checks"] == true])
		info("Codex CLI", map[bool]string{true: "Available", false: "Not found"}[d["codex_found"] == true])
	case "instances":
		info("Workspace", p.workspaceLabel(m.name))
		info("Managed", d["managed_running"])
		if pid := d["managed_pid"]; pid != nil {
			info("PID", pid)
		}
		info("External PIDs", d["external_pids"])
	case "daemon":
		info("Workspace", p.workspaceLabel(m.name))
		info("Running", d["running"])
		info("Healthy", d["healthy"])
		verb := "Start"
		if d["running"] == true {
			verb = "Stop"
			info("PID", d["pid"])
		}
		p.choices = append(p.choices, option{"", verb + " daemon", strings.ToLower(verb)})
	}
	p.begin("pick", settingNames[p.settingKey], "adminInfo", "")
	return nil
}
