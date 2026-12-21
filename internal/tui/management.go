package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
	tea "github.com/charmbracelet/bubbletea"
)

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}
func (p *pane) editProfile() {
	if p.selected() != "" {
		p.editWorkspace()
		return
	}
	p.editAccount()
}

func (p *pane) editAccount() {
	n := p.selected()
	g := p.groupAtCursor()
	alias := p.publicText(p.cfg.AccountNames[p.currentAccountKey()])
	p.choices = []option{{"Account name", firstDisplay(alias, "Default name"), "accountName"}}
	members := []string{n}
	if g != "" {
		members = p.accountGroups(p.names())[g]
	}
	for _, member := range members {
		p.choices = append(p.choices, option{"", p.memberLabel(member), "member/" + p.workspaceRef(member)})
	}
	p.begin("pick", "Edit Account", "editProfile", "")
}
func (p *pane) editWorkspace() {
	n := p.selected()
	pr := p.cfg.Profiles[n]
	r := p.reports[pr.ID]
	p.choices = []option{
		{"Workspace name", p.memberName(n), "label"},
	}
	if p.groupAtCursor() == "" {
		alias := p.publicText(p.cfg.AccountNames[p.currentAccountKey()])
		p.choices = append(p.choices, option{"Account name", firstDisplay(alias, "Default name"), "accountName"})
	}
	if r.auth == "Signed out" || (r.key == "" && (r.auth == "" || r.auth == "Unknown")) {
		p.choices = append(p.choices, option{"", "Sign in", "login"})
	}
	p.choices = append(p.choices, option{"", "Remove workspace", "remove"})
	p.begin("pick", "Edit Workspace · "+p.memberLabel(n), "editProfile", "")
}

func elapsed(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "Just now"
	case d < 2*time.Minute:
		return "1 minute ago"
	case d < time.Hour:
		return fmt.Sprintf("%d minutes ago", int(d.Minutes()))
	case d < 2*time.Hour:
		return "1 hour ago"
	default:
		return fmt.Sprintf("%d hours ago", int(d.Hours()))
	}
}

func (p *pane) resourceOptions() []line {
	s := p.cfg.Sharing
	enabled := s != nil && !s.Disabled
	opts := []line{p.settingRow("share/enabled", "Share resources", onOff(enabled))}
	if !enabled {
		return opts
	}
	source := "Choose a workspace"
	if s.SourceID != "" {
		source = p.workspaceLabel(p.cfg.SharingSource())
		if p.cfg.SharingSource() == "" {
			source = "Choose again"
		}
	}
	auto := "Off"
	if s.Auto {
		auto = "On"
		if !s.ManagedAuto {
			auto = "Requested"
			if s.Approved {
				auto = "Approved"
			}
		}
	}
	return append(opts,
		p.settingRow("share/source", "Copy from", source),
		p.settingRow("share/recipients", "Share with", ""),
		p.settingRow("share/mcp", "MCP servers", onOff(s.MCP)),
		p.settingRow("share/skills", "Skills", onOff(s.Skills)),
		p.settingRow("share/instructions", "Global Instructions", onOff(s.Instructions)),
		p.settingRow("share/auto", "Sync automatically", auto),
		p.settingRow("share/preview", "Review changes", ""))
}
func (p *pane) sharedMenu() {
	p.mode, p.action = "", ""
	p.instructionPlans = nil
	p.parents = nil
	p.focused = true
	if p.field < 2 || p.field >= 2+len(p.resourceOptions()) {
		p.field = 2
	}
	p.notice = ""
}
func (p *pane) recipient(n string) (string, string) {
	pr, ok := p.cfg.Profiles[n]
	s := p.cfg.Sharing
	switch {
	case !ok || s == nil || s.Disabled || pr.ID == "":
		return "Blocked", ""
	case pr.ID == s.SourceID:
		return "Source", ""
	case p.cfg.SharingSource() == "":
		return "Not included", ""
	case !pr.External:
		if s.Excluded[pr.ID] {
			return "Excluded", "include"
		}
		return "Included", "exclude"
	case pr.Identity == "":
		return "Blocked · unverified", ""
	case s.Recipients[pr.ID]:
		return "Authorized", "revoke"
	default:
		return "Needs authorization", "authorize"
	}
}

// Short workspace names are sufficient unless two destinations share a name.
func (p *pane) sharingLabels() map[string]string {
	labels, counts := map[string]string{}, map[string]int{}
	for n := range p.cfg.Profiles {
		labels[n] = p.memberLabel(n)
		counts[strings.ToLower(labels[n])]++
	}
	for n, label := range labels {
		if counts[strings.ToLower(label)] > 1 {
			labels[n] = p.workspaceLabel(n)
		}
	}
	return labels
}

func (p *pane) changeSharing(v string) tea.Cmd {
	s := p.cfg.Sharing
	if s == nil {
		s = &config.Sharing{Disabled: true}
	}
	if v == "enabled" {
		p.selectValue(v, "Share resources")
		return nil
	}
	if s.Disabled {
		return nil
	}
	switch v {
	case "recipients":
		labels := p.sharingLabels()
		source := p.cfg.SharingSource()
		p.choices = []option{{"Source", firstDisplay(labels[source], "Not selected"), ""}, {"", "Destinations", ""}}
		for _, n := range p.orderedNames() {
			if n == source {
				continue
			}
			state, op := p.recipient(n)
			id := ""
			if op != "" {
				id = p.cfg.Profiles[n].ID
			}
			p.choices = append(p.choices, option{labels[n], state, id})
		}
		if len(p.choices) == 2 {
			p.choices = append(p.choices, option{"", "No other workspaces", ""})
		}
		p.begin("pick", "Share with", "recipient", "")
		p.notice = "Excluding stops future copies. Existing files are kept."
		if source == "" {
			p.notice = "Choose a source first"
		}
	case "source":
		p.choices = nil
		for _, n := range p.orderedNames() {
			p.choices = append(p.choices, option{"", p.workspaceLabel(n), n})
		}
		p.choices = append(p.choices, option{"", "Clear source", "--clear"})
		p.begin("pick", "Copy from · choose a workspace", "source", "")
	case "preview":
		if p.cfg.SharingSource() == "" {
			p.notice = "Choose a source first"
			return nil
		}
		if !s.MCP && !s.Skills && !s.Instructions && !s.InstructionHistory {
			p.notice = "Choose resources first"
			return nil
		}
		return p.apply("review", "sharing", "preview")
	case "mcp", "skills", "instructions", "auto":
		p.selectValue(v, map[string]string{"auto": "Sync automatically", "mcp": "MCP servers", "skills": "Skills", "instructions": "Global Instructions"}[v])
	}
	return nil
}
func (p *pane) shareStatus() string {
	s := p.cfg.Sharing
	if s == nil || s.Disabled {
		return "Sharing is off"
	}
	state := "Review required"
	switch {
	case p.cfg.SharingSource() == "":
		state = "Blocked · choose a source"
	case !s.MCP && !s.Skills && !s.Instructions && !s.InstructionHistory:
		state = "Blocked · choose resources"
	case s.Status == "Sync failed":
		return "Sync failed · review destinations"
	case p.cfg.Profiles[p.cfg.SharingSource()].External:
		state = "External source · review changes"
	case s.ReviewInstructions && s.Instructions:
		state = "Review Global Instructions"
	case s.Status == "Preview required":
		state = s.Status
	case s.ManagedAuto && s.Status == "":
		state = "Ready"
	case !s.ManagedAuto && !s.Approved && s.Auto:
		state = "Auto sync requested · review required"
	case !s.ManagedAuto && !s.Approved:
		state = "Review required"
	case s.Status == "Review required":
		state = s.Status
	case s.Status == "Pending conflicts" || s.Status == "Incompatible resources":
		state = s.Status
	case s.Status == "Updated":
		state = "Configuration updated"
	case s.Status == "In sync":
		state = "Configuration in sync"
	case s.Approved:
		state = "Approved"
	}
	if last, err := time.Parse(time.RFC3339, s.Last); err == nil && (s.Status == "Updated" || s.Status == "In sync") {
		state += " · " + elapsed(p.now.Sub(last))
	}
	return state
}
func (p *pane) showReview(d record) {
	p.review, _ = d["review"].(string)
	p.choices = nil
	add := func(key, value string) { p.choices = append(p.choices, option{key, value, ""}) }
	list := func(key string) []string { v, _ := d[key].([]string); return v }
	source, _ := d["source"].(string)
	s := p.cfg.Sharing
	valid := s != nil && !s.Disabled && d["source_id"] == s.SourceID && p.review != "" && source != "" && source == p.cfg.SharingSource() &&
		d["enabled"] == true && (s.MCP || s.Skills || s.Instructions || s.InstructionHistory) && (d["instructions"] == true) == s.Instructions && d["mcp"] == s.MCP && d["skills"] == s.Skills
	labels := p.sharingLabels()
	add("Source", firstDisplay(labels[source], "Unavailable"))
	p.instructionPlans = map[string]sharedmcp.InstructionPlan{}
	if src, ok := d["instruction_source"].(sharedmcp.InstructionSource); ok {
		add("Global Instructions", src.State)
		if src.Override {
			add("Override", "Global override may take precedence")
		}
		if src.State == "Conflict" {
			add("Source", "Check for a received block or unsafe content")
		}
	}
	add("", "Destinations")
	profiles, _ := d["profiles"].(record)
	targets := list("targets")
	ready, blocked, partial := 0, 0, 0
	for _, n := range p.orderedNames() {
		if n == source {
			continue
		}
		detail, _ := profiles[n].(record)
		skills, _ := detail["skills"].(sharedmcp.SkillPlan)
		target := slices.Contains(targets, n)
		if target {
			pr := p.cfg.Profiles[n]
			if detail["id"] != pr.ID || s == nil || s.Excluded[pr.ID] || pr.External && (pr.Identity == "" || !s.Recipients[pr.ID]) {
				valid = false
			}
		}
		state := "Up to date"
		reason, _ := detail["error"].(string)
		switch {
		case detail["error"] != nil || slices.Contains(list("failed"), n):
			message := firstDisplay(map[string]string{"mcp_unavailable": "MCP settings unavailable", "skills_unavailable": "Skills unavailable"}[reason], "Cannot read destination")
			ip, _ := detail["instructions"].(sharedmcp.InstructionPlan)
			skillsReady := reason == "mcp_unavailable" && skills.Changed() && len(skills.Remove) == 0
			mcpReady := reason == "skills_unavailable" && detail["changed"] == true
			if target && (ip.Changed() || skillsReady || mcpReady) {
				state = "Partial · " + message
				partial++
			} else {
				state = "Blocked · " + message
				blocked++
			}
		case slices.Contains(list("excluded"), n):
			state = "Excluded"
		case slices.Contains(list("external"), n):
			state = "Not included"
			if p.cfg.Profiles[n].Identity == "" {
				state = "Blocked · identity not verified"
			}
		case target:
			state = "Ready"
			ready++
			if slices.Contains(list("pending"), n) {
				state = "Ready · local changes kept"
			}
		case slices.Contains(list("pending"), n):
			state = "Pending · local changes protected"
			if len(skills.Remove) > 0 {
				state = "Pending · skill removal blocked"
			}
			blocked++
		case detail == nil:
			valid = false
			state = "Unavailable"
		}
		add(labels[n], state)
		if ip, ok := detail["instructions"].(sharedmcp.InstructionPlan); ok {
			p.instructionPlans[n] = ip
			add("    Instructions", ip.State)
			if ip.Override {
				add("    Override", "Global override may take precedence")
			}
		}
		overrides, _ := detail["local_overrides"].([]string)
		excluded, _ := detail["excluded"].([]string)
		for _, k := range overrides {
			add("    Keep local MCP", p.publicText(k))
		}
		for _, k := range excluded {
			add("    Excluded MCP", p.publicText(k))
		}
		for _, k := range skills.Conflicts {
			add("    Keep local skill", p.publicText(k))
		}
		for _, k := range skills.Remove {
			add("    Keep skill", p.publicText(k))
		}
	}
	if len(p.cfg.Profiles) == 1 {
		add("None", "")
	}
	resources := []string{}
	if d["mcp"] == true {
		resources = append(resources, "MCP servers")
	}
	if d["skills"] == true {
		resources = append(resources, "Skills")
	}
	if s != nil && s.Instructions {
		resources = append(resources, "Global Instructions")
	}
	if len(resources) > 0 {
		add("Resources", strings.Join(resources, " · "))
	}
	for _, kind := range []struct{ key, label string }{
		{"added", "Add"}, {"updated", "Update"}, {"retained", "Keep"}, {"incompatible", "Incompatible · skip"}, {"conflicts", "Conflict"},
	} {
		names := slices.Clone(list(kind.key))
		slices.SortFunc(names, compareNames)
		for _, k := range names {
			add(kind.label, p.publicText(k))
		}
	}
	planned := ready + partial
	canApply := valid && planned == len(targets) && (planned > 0 || blocked == 0 && len(profiles) > 0)
	var result string
	action, label := "approve", "Apply changes"
	switch {
	case !valid || planned != len(targets):
		result = "Plan unavailable · review again"
	case !canApply:
		result = "No destinations ready"
	case partial > 0:
		result = "Only available resources will change"
	case ready == 0 && len(list("added"))+len(list("updated"))+len(list("conflicts")) == 0:
		result = "Destinations up to date"
		label = "Approve sharing policy"
		if s.Approved {
			canApply = false
		}
	case ready == 0:
		result = "Shared resources only"
	case ready == 1:
		result = "1 destination ready"
	default:
		result = fmt.Sprintf("%d destinations ready", ready)
	}
	if canApply && len(list("conflicts")) > 0 {
		action, label = "preferSource", "Use source for shared conflicts"
	}
	if partial == 0 && ready > 0 && canApply && (blocked > 0 || len(list("external"))+len(list("excluded")) > 0) {
		result = "Only ready destinations will change"
	}
	add("Result", result)
	maintenance := false
	if valid {
		for _, n := range p.orderedNames() {
			ip, ok := p.instructionPlans[n]
			if !ok {
				continue
			}
			choice := func(label, verb string) {
				p.choices = append(p.choices, option{"", label + " · " + labels[n], verb + "/" + n})
			}
			if ip.State == "Conflict" {
				choice("Keep local changes", "keep")
			}
			old, next := ip.Differences()
			if old != next && next != "" {
				choice("View differences", "diff")
			}
			if ip.Adopt {
				choice("Adopt existing instructions", "adopt")
			}
			if ip.Prepend {
				choice("Share above personal instructions", "prepend")
			}
			if ip.Restore {
				choice("Restore shared instructions", "restore")
			}
			maintenance = maintenance || ip.Remove || ip.Undo
		}
	}
	if canApply && (s.MCP || s.Skills || s.Instructions) {
		p.choices = append(p.choices, option{"", label, action})
	}
	if maintenance {
		p.choices = append(p.choices, option{"", "Remove or undo shared instructions", "manage/"})
	}
	p.begin("pick", "Review changes", "review", "")
	p.notice = "Copies settings and skills. Runtime behavior is not tested."
	if len(p.instructionPlans) > 0 {
		p.notice = "Existing personal instructions will be preserved."
	}
}

type autoResult struct {
	base *config.Config
	cfg  *config.Config
	err  error
}

func (p *pane) autoSync() tea.Cmd {
	s := p.cfg.Sharing
	if p.call == nil || s == nil || s.Disabled || p.cfg.SharingSource() == "" || p.cfg.Profiles[p.cfg.SharingSource()].External || (!s.ManagedAuto && !s.Approved) || !s.Auto || p.syncing || p.working != "" || p.mode != "" || p.now.Sub(p.lastSync) < time.Minute {
		return nil
	}
	p.syncing = true
	p.lastSync = p.now
	base, call := p.cfg, p.call
	return func() tea.Msg {
		_, e := call("", "", "sharing", "sync", "auto")
		cfg, err := config.LoadAvailable()
		if e == nil {
			e = err
		}
		return autoResult{base, cfg, e}
	}
}
