package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

type operation func(string, string, ...string) (any, error)
type record = map[string]any

var sections = []string{"Accounts", "MCPs", "Skills", "Settings"}
var preferences = []string{"Shared Resources", "Privacy", "Behavior", "Advanced"}
var settingGroups = map[string][]string{
	"Privacy":  {"email"},
	"Behavior": {"default"},
	"Advanced": {"native", "diagnostics", "reset"},
}
var settingNames = map[string]string{
	"default": "Default workspace", "diagnostics": "Diagnostics", "email": "Show email",
	"reset": "Reset interface", "native": "Codex CLI",
}

func (p *pane) settingLabel(key string) line {
	value := ""
	switch key {
	case "default":
		value = p.workspaceLabel(p.cfg.DefaultProfile)
	case "email":
		value = p.settings[key]
		if value != "" {
			value = strings.ToUpper(value[:1]) + value[1:]
		}
	}
	return p.settingRow("option/"+key, settingNames[key], value)
}

type report struct {
	localIdentity
	diagnostic         string
	sandbox, approval  string
	credential         string
	workspace          string
	email              string
	models             []appserver.Model
	id, state, auth    string
	key, model, effort string
	invalid, cacheErr  bool
	pid, external      int
	at                 time.Time
	limits             []appserver.Quota
	stale              bool
}
type registryRead struct {
	base, cfg *config.Config
	err       error
}

func (p *pane) reload() tea.Cmd {
	if p.reloading {
		return nil
	}
	p.reloading = true
	base := p.cfg
	return func() tea.Msg { cfg, err := config.LoadAvailable(); return registryRead{base, cfg, err} }
}

type pulse time.Time
type result struct {
	cfg          *config.Config
	action, name string
	value        any
	err          error
}
type catalogState struct {
	names  []string
	status map[string][]string
	err    bool
}
type pane struct {
	formTop       int
	reloading     bool
	welcomeChoice int
	setup         setupState
	parents       []formState
	managerParent *formState
	adminName     string
	adminID       string

	active        map[string]bool
	activityStamp time.Time

	settingKey                              string
	field                                   int
	focused                                 bool
	focusGroup, accountQuery                string
	nextSession                             string
	fallbackID                              string
	targetGroup, targetID, recipientID      string
	lastSync                                time.Time
	syncing                                 bool
	review                                  string
	instructionPlans                        map[string]sharedmcp.InstructionPlan
	lastProfile, lastID, lastQuery, addedID string
	backdrop                                backdrop
	terminalW, terminalH                    int
	skills, dry                             bool
	colors                                  string
	watch                                   map[string]bool
	rescan                                  map[string]bool
	target                                  string
	catalogAgain                            bool
	ctx                                     context.Context
	call                                    operation
	launch                                  func(string, string, config.Preferences, bool) error
	renderer                                *lipgloss.Renderer
	cfg                                     *config.Config
	settings                                config.UISettings
	filter                                  string
	w, h, section, row, scroll              int
	query, notice, working                  string
	mode, action, caption, first            string
	edit                                    []rune
	cursor, choice                          int
	choices                                 []option
	reports                                 map[string]report
	pending                                 map[string]bool
	catalog                                 catalogState
	now, last                               time.Time
	slots                                   chan struct{}
}
type option struct{ key, label, value string }

func Workspace(ctx context.Context, out io.Writer, filter string, call operation, launch func(string, string, config.Preferences, bool) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p, err := newPane(ctx, filter, call, launch)
	if err != nil {
		return err
	}
	p.backdrop = unknown
	c := outputConsole(out)
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithOutput(out), tea.WithAltScreen(),
		tea.WithMouseCellMotion(), tea.WithFilter(c.inputFilter(out))}
	program := tea.NewProgram(p, opts...)
	if c.hwnd != 0 {
		go c.watch(ctx, program)
	}
	_, err = program.Run()
	cancel()
	// Let cancelled stdio queries reap their children and clean private homes.
	deadline := time.After(2 * time.Second)
	for range cap(p.slots) {
		select {
		case p.slots <- struct{}{}:
		case <-deadline:
			return err
		}
	}
	return err
}
func newPane(ctx context.Context, filter string, call operation, launch func(string, string, config.Preferences, bool) error) (*pane, error) {
	var stamp time.Time
	if path, err := config.ConfigPath(); err == nil {
		if info, err := os.Stat(path); err == nil {
			stamp = info.ModTime()
		}
	}
	cfg, err := config.LoadAvailable()
	if err != nil {
		return nil, err
	}
	s, e := config.LoadUI()
	p := &pane{watch: map[string]bool{}, rescan: map[string]bool{}, ctx: ctx, filter: filter, call: call, launch: launch, cfg: cfg, settings: s, w: frameWidth, h: frameHeight, now: time.Now(), reports: map[string]report{}, pending: map[string]bool{}, slots: make(chan struct{}, 4)}
	p.colors, _ = config.ThemeColors(s["theme"])
	p.renderer = lipgloss.NewRenderer(io.Discard)
	profile := termenv.TrueColor
	if _, off := os.LookupEnv("NO_COLOR"); off {
		profile = termenv.Ascii
	}
	p.renderer.SetColorProfile(profile)
	for _, name := range p.names() {
		pr := cfg.Profiles[name]
		p.reports[pr.ID] = cached(pr)
	}
	if call != nil && len(cfg.Profiles) == 0 && !cfg.SkipSetup {
		p.setup.missing = codex.Pin != "" && !nativeReady()
		if !p.setup.missing {
			p.setup.homes = discoverHomes(cfg)
		}
	}
	p.activityStamp = stamp
	if len(cfg.Profiles) > 0 {
		p.refreshActivity()
	}
	if len(cfg.Unavailable) > 0 {
		p.notice = "Workspace unavailable · check directories and refresh"
	}
	if e != nil {
		p.notice = "Invalid ui.json · Settings → reset"
	}
	return p, nil
}
func tick() tea.Cmd           { return tea.Tick(3*time.Second, func(t time.Time) tea.Msg { return pulse(t) }) }
func (p *pane) Init() tea.Cmd { return tea.Batch(tick(), p.refresh(true, false)) }
func (p *pane) names() []string {
	if p.filter != "" {
		if _, ok := p.cfg.Profiles[p.filter]; ok {
			return []string{p.filter}
		}
		return nil
	}
	return p.orderedNames()
}
func (p *pane) list() []string {
	var items []string
	switch p.section {
	case 1, 2:
		items = p.catalog.names
	case 3:
		items = preferences
	default:
		items = p.accounts()
	}
	if p.query == "" {
		return items
	}
	if p.section == 0 {
		groups := p.accountGroups(p.names())
		return slices.DeleteFunc(items, func(n string) bool {
			if strings.HasPrefix(n, groupPrefix) {
				for _, member := range groups[n[1:]] {
					if p.accountMatch(member) {
						return false
					}
				}
			} else if g := p.groupKey(n); len(groups[g]) > 1 && p.accountMatch(groupPrefix+g) {
				return false
			}
			return !p.accountMatch(n)
		})
	}
	var matches []string
	for _, s := range items {
		if match(s, p.query) {
			matches = append(matches, s)
		}
	}
	return matches
}
func match(s, q string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(q)) }

// cursorItem includes account headers. Only selected may resolve a launch target.
func (p *pane) selected() string {
	n := p.cursorItem()
	if strings.HasPrefix(n, groupPrefix) {
		return ""
	}
	return n
}
func (p *pane) cursorItem() string {
	items := p.list()
	if p.row < 0 || p.row >= len(items) {
		return ""
	}
	return items[p.row]
}
func (p *pane) byID(id string) string {
	for n, pr := range p.cfg.Profiles {
		if id != "" && pr.ID == id {
			return n
		}
	}
	return ""
}

func (p *pane) selectName(name string) {
	items := p.list()
	idx := slices.Index(items, name)
	if p.section == 0 && name != "" && !strings.HasPrefix(name, groupPrefix) && (idx < 0 || p.focusGroup == "") && slices.Contains(items, groupPrefix+p.groupKey(name)) {
		idx = slices.Index(items, groupPrefix+p.groupKey(name))
	}
	p.row = max(0, idx)
	if p.section != 0 || p.cfg.Profiles[name].ID != p.addedID {
		p.addedID = ""
	}
	if p.focusGroup != "" && (p.section != 0 || idx < 0 || !slices.Contains(items, groupPrefix+p.focusGroup) || p.groupKey(items[p.row]) != p.focusGroup) {
		g := p.focusGroup

		p.focusGroup, p.nextSession = "", ""
		p.row = max(0, slices.Index(p.list(), groupPrefix+g))
	}
	p.scroll = 0
}
func (p *pane) interval() time.Duration {
	n, _ := strconv.Atoi(p.settings["refresh"])
	return time.Duration(n) * time.Second
}
func (p *pane) refreshTargetsByID(id string) tea.Cmd {
	for _, n := range p.names() {
		if p.cfg.Profiles[n].ID == id {
			return p.refreshNames([]string{n}, false, false)
		}
	}
	return nil
}
func (p *pane) refreshMissing() tea.Cmd        { return p.refreshTargets(true, false, true) }
func (p *pane) refresh(all, scan bool) tea.Cmd { return p.refreshTargets(all, scan, false) }
func (p *pane) refreshTargets(all, scan, missing bool) tea.Cmd {
	if !missing {
		p.last = p.now
	}
	if p.section == 1 || p.section == 2 {
		return p.loadCatalog()
	}
	if p.section == 3 && !all {
		return nil
	}
	names := p.names()
	if !all {
		names = []string{p.selected()}
	}
	if missing && p.last.IsZero() {
		p.last = p.now
	}
	return p.refreshNames(names, scan, missing)
}
func (p *pane) refreshNames(names []string, scan, missing bool) tea.Cmd {
	cmds := []tea.Cmd{}
	for _, name := range names {
		pr := p.cfg.Profiles[name]
		id := pr.ID
		if missing && p.reports[id].state != "" {
			continue
		}
		if scan && id != "" {
			p.watch[id] = true
		}
		if p.pending[id] && scan {
			p.rescan[id] = true
		}
		if id == "" || p.pending[id] {
			continue
		}
		p.pending[id] = true
		ctx, call, slots := p.ctx, p.call, p.slots
		watch := p.watch[id]
		cmds = append(cmds, func() tea.Msg {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return nil
			}
			return inspectProfile(ctx, call, name, pr, watch)
		})
	}
	return tea.Batch(cmds...)
}
func inspect(call operation, name, id string, scan bool) report {
	r := report{id: id, state: "Unavailable", auth: "Unknown", external: -1, stale: true}
	get := func(args ...string) record {
		v, err := call(name, id, args...)
		if err != nil {
			return nil
		}
		d, _ := v.(record)
		if d["id"] != id {
			return nil
		}
		return d
	}
	d := get("daemon", "status", name)
	if d == nil {
		return r
	}
	if scan {
		if ids, ok := get("instances", name)["external_pids"].([]int); ok {
			r.external = len(ids)
		}
	}
	if d["running"] != true {
		r.state = "Stopped"
		return r
	}
	r.pid, _ = d["pid"].(int)
	r.state = "Unhealthy"
	if d["healthy"] != true {
		return r
	}
	r.state = "Running"
	if a := get("account", name); a != nil {
		r.auth = "Signed out"
		if a["authenticated"] == true {
			r.workspace, _ = a["workspace"].(string)
			r.email, _ = a["email"].(string)
			r.auth = "Signed in"
			if plan, _ := a["plan"].(string); plan != "" {
				r.plan = workspaceType(plan)
				r.auth += " · " + plan
			}
		}
	}
	if r.auth == "Signed out" {
		return r
	}
	d = get("limits", name)
	if d == nil {
		return r
	}
	return withLimits(r, d)
}
func withLimits(r report, d record) report {
	q, _ := d["limits"].(appserver.Quota)
	if q.Primary != nil || q.Secondary != nil {
		r.limits = append(r.limits, q)
	}
	byID, _ := d["by_id"].(map[string]appserver.Quota)
	keys := []string{}
	for k := range byID {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v := byID[k]
		if k == q.ID && len(r.limits) > 0 || v.Primary == nil && v.Secondary == nil {
			continue
		}
		if v.ID == "" {
			v.ID = k
		}
		r.limits = append(r.limits, v)
	}
	if len(r.limits) > 0 {
		r.at = time.Now()
		r.stale = false
	}
	return r
}
func (p *pane) loadCatalog() tea.Cmd {
	if p.pending["catalog"] {
		p.catalogAgain = true
		return nil
	}
	p.pending["catalog"] = true
	call, kind := p.call, p.kind()
	return func() tea.Msg {
		state := catalogState{status: map[string][]string{}}
		v, err := call("", "", kind, "diagnose")
		if err != nil {
			state.err = true
			return state
		}
		d := v.(record)
		names := "servers"
		if kind == "skills" {
			names = "skills"
		}
		state.names, _ = d[names].([]string)
		slices.SortFunc(state.names, compareNames)
		profiles, _ := d["profiles"].(record)
		external, _ := d["external"].([]string)
		all := slices.Clone(external)
		for n := range profiles {
			all = append(all, n)
		}
		slices.SortFunc(all, compareNames)
		for _, n := range all {
			detail, _ := profiles[n].(record)
			overrides, _ := detail["local_overrides"].([]string)
			excluded, _ := detail["excluded"].([]string)
			plan, _ := detail["skills"].(sharedmcp.SkillPlan)
			for _, resource := range append([]string{""}, state.names...) {
				label := "In sync"
				switch {
				case detail == nil:
					label = "External · read only"
				case detail["error"] != nil:
					label = "Unavailable"
				case slices.Contains(overrides, resource):
					label = "Local override"
				case slices.Contains(excluded, resource):
					label = "Legacy divergence"
				case slices.Contains(plan.Conflicts, resource):
					label = "Local conflict"
				case len(plan.Conflicts) > 0:
					label = "Conflict · " + strings.Join(plan.Conflicts, ", ")
				case detail["changed"] == true:
					label = "Sync pending"
				}
				state.status[resource] = append(state.status[resource], fit(n, 19)+"  "+label)
			}
		}
		return state
	}
}
func (p *pane) kind() string {
	if p.section == 2 {
		return "skills"
	}
	return "mcp"
}
func (p *pane) resource(args ...string) tea.Cmd {
	args = append([]string{p.kind()}, args...)
	if p.dry {
		p.dry = false
		return p.apply("resourcePreview", append([]string{"--dry-run"}, args...)...)
	}
	return p.apply("catalog", args...)
}
func (p *pane) apply(action string, args ...string) tea.Cmd {
	if p.working != "" {
		return nil
	}
	p.working = action
	call := p.call
	name := p.selected()
	id := ""
	if p.section == 0 && action != "add" && action != "import" {
		id = p.cfg.Profiles[name].ID
	}
	if action == "admin" || action == "adminChange" {
		name, id = p.adminName, p.adminID
	}
	if action == "sharing" && len(args) == 4 && args[1] == "recipient" {
		name = args[2]
		id = p.cfg.Profiles[name].ID
	}
	if action == "sharing" && len(args) == 3 && args[1] == "source" && args[2] != "--clear" {
		name = args[2]
		id = p.cfg.Profiles[name].ID
	}
	return func() tea.Msg {
		r := result{name: name, action: action}
		r.value, r.err = call(name, id, args...)
		if r.err == nil {
			switch action {
			case "settings", "catalog", "review", "admin":
			default:
				r.cfg, r.err = config.LoadAvailable()
				if r.err != nil {
					r.action = "registry"
				}
			}
		}
		return r
	}
}
func (p *pane) finish(m result) tea.Cmd {
	p.working = ""
	if m.action == "loginUnavailable" && m.err == nil {
		p.cfg = m.cfg
		p.setup.missing = true
		p.welcomeChoice = 0
		p.notice = "Could not start Codex · check the executable"
		return nil
	}
	if m.action == "repair" {
		if m.err != nil {
			p.notice = "No trusted Codex CLI found · select a valid codex.exe"
			return nil
		}
		p.setup.missing = false
		p.welcomeChoice = 0
		if len(p.cfg.Profiles) == 0 {
			p.setup.homes = discoverHomes(p.cfg)
		}
		p.notice = "Codex CLI verified"
		return nil
	}
	if m.action == "admin" || m.action == "adminChange" {
		return p.finishAdmin(m)
	}
	if m.action == "launch" && m.err != nil {
		p.notice = launchNotice(m.err)
		return nil
	}
	if m.action == "detached" {
		if errors.Is(m.err, errTerminal) {
			if p.cfg.Profiles[m.name].ID != p.fallbackID || p.selected() != m.name {
				p.notice = "Workspace changed · select again"
				return nil
			}
			p.choices = []option{{"", "Stay in CodXS", "cancel"}, {"", "Open here instead", "replace"}}
			p.begin("pick", "Terminal layout unavailable", "fallback", "")
			return nil
		}
		if m.err != nil {
			p.notice = launchNotice(m.err)
			if errors.Is(m.err, context.DeadlineExceeded) {
				p.notice = "Terminal timed out · check for a new session before retrying"
			}
			return nil
		}
		p.notice = "Sent to terminal"
		p.refreshActivity()
		return nil
	}
	if m.action == "accountName" {
		if m.err != nil {
			p.mode = "input"
			p.notice = "Could not save account name"
			return nil
		}
		if p.cfg.AccountNames == nil {
			p.cfg.AccountNames = make(map[string]string)
		}
		if name := m.value.(string); name != "" {
			p.cfg.AccountNames[m.name] = name
		} else {
			delete(p.cfg.AccountNames, m.name)
		}
		p.cancelForm()
		p.notice = "Saved"
		return nil
	}
	if m.err != nil && (m.action == "review" || m.action == "sharing") {
		p.sharedMenu()
		p.notice = "Choose a source account and choose resources first"
		if m.err.Error() == "review_required" {
			p.notice = "Plan changed · select Review changes again"
		} else if s := p.cfg.Sharing; s != nil && s.SourceID != "" && (s.MCP || s.Skills || s.Instructions) {
			p.notice = "Check access to the source and destinations · preview again"
		}
		return nil
	}
	if m.action == "review" {
		p.showReview(m.value.(record))
		return nil
	}
	if m.action == "sharing" {
		p.cfg = m.cfg
		if len(p.parents) > 0 && p.parents[len(p.parents)-1].action == "recipient" {
			p.cancelForm()
			if p.mode == "pick" && p.action == "recipient" {
				filter, cursor, top := p.edit, p.cursor, p.formTop
				p.changeSharing("recipients")
				p.edit, p.cursor, p.formTop = filter, cursor, top
				if at := slices.IndexFunc(p.menu(), func(o option) bool { return o.value == p.recipientID }); at >= 0 {
					p.choice = at
				} else {
					p.selectVisible(p.menu())
				}
				return nil
			}
		}
		p.sharedMenu()

		p.lastSync = p.now
		return nil
	}
	if m.err != nil && m.action == "import" && p.action == "home" {
		p.mode = "input"
		p.notice = "Import failed · choose an accessible, unregistered Codex home"
		return nil
	}
	if m.err != nil {
		var problem codex.Problem
		if errors.As(m.err, &problem) {
			p.notice = problem.Error()
			return nil
		}
		p.notice = firstDisplay(failures[m.action], "Operation failed · refresh and retry")
		if m.action == "catalog" || m.action == "resourcePreview" || m.action == "inspect" {
			p.notice = firstDisplay(map[string]string{"unsupported_platform": "Command targets another operating system", "unsafe_resource": "Rejected · check credentials, paths or links", "unsupported_format": "Unsupported fields or package layout", "resource_missing": "No matching item or revision", "resource_conflict": "Conflict · check name, transport or ownership"}[m.err.Error()], "Catalog unavailable · check permissions and format")
		}
		return nil
	}
	p.notice = "Saved"
	if m.action == "reload" {
		p.notice = ""
	}
	if m.action == "settings" {
		p.settings = m.value.(config.UISettings)
		p.colors, _ = config.ThemeColors(p.settings["theme"])
		return nil
	}
	if m.action == "daemon" || m.action == "launch" || m.action == "login" {
		id := p.cfg.Profiles[m.name].ID
		if p.pending[id] {
			p.rescan[id] = true
		}
	}
	if m.action == "launch" {
		p.notice = "Returned from Codex"
		p.refreshActivity()
	}
	if m.action == "inspect" {
		d := m.value.(record)
		if p.skills {
			p.notice = fmt.Sprintf("%s · SKILL.md · %v files", m.name, d["files"])
		} else {
			fields, _ := d["fields"].([]string)
			p.notice = fmt.Sprintf("%s · %v · %s", m.name, d["transport"], strings.Join(fields, ", "))
		}
		return nil
	}
	if m.action == "resourcePreview" {
		d := m.value.(record)
		pending, _ := d["pending"].([]string)
		p.notice = fmt.Sprintf("Preview · %d pending · no writes", len(pending))
		if len(pending) > 0 {
			p.notice += " · " + strings.Join(pending, ", ")
		}
		return nil
	}
	if m.action == "catalog" {
		if pending, _ := m.value.(record)["pending"].([]string); len(pending) > 0 {
			p.notice = "Catalog saved · sync pending for " + strings.Join(pending, ", ")
		}
		if p.pending["catalog"] {
			p.catalogAgain = true
			return nil
		}
		return p.loadCatalog()
	}
	selected := m.name
	if m.action == "reload" {
		selected = p.cursorItem()
	}
	// After removal prefer the next surviving sibling, then the previous one.
	var neighbor string
	if m.action == "remove" && m.cfg != nil {
		names := p.names()
		if at := slices.Index(names, m.name); at >= 0 {
			for _, i := range []int{at + 1, at - 1} {
				if i < 0 || i >= len(names) {
					continue
				}
				n := names[i]
				if neighbor == "" || p.groupKey(n) == p.focusGroup {
					neighbor = p.cfg.Profiles[n].ID
					if p.focusGroup == "" || p.groupKey(n) == p.focusGroup {
						break
					}
				}
			}
		}
	}
	if d, ok := m.value.(record); ok {
		if n, _ := d["name"].(string); n != "" {
			selected = n
		}
	}
	if m.cfg != nil {
		id := p.cfg.Profiles[selected].ID
		p.cfg = m.cfg
		if id != "" && m.action != "add" && m.action != "import" {
			selected = p.byID(id)
		}
		for _, name := range p.names() {
			pr := p.cfg.Profiles[name]
			r := p.reports[pr.ID]
			l := readProfile(pr)
			if r.key != l.key || r.credential != l.credential || r.id == "" {
				r = cached(pr)
			}
			r.model, r.effort, r.invalid = l.model, l.effort, l.invalid
			r.sandbox, r.approval = l.sandbox, l.approval
			p.reports[pr.ID] = r
		}
	}
	if m.action == "label" && len(p.parents) > 0 {
		p.cancelForm()
		p.notice = "Saved"
		return nil
	}
	if p.filter != "" && m.action == "rename" {
		p.filter = selected
	}
	if m.action == "remove" && p.filter == m.name {
		p.filter = ""
	}
	if m.action == "remove" {
		selected = p.byID(neighbor)
		if p.focusGroup != "" && (p.groupKey(selected) != p.focusGroup || len(p.accountGroups(p.names())[p.focusGroup]) < 2) {
			p.focusGroup, p.accountQuery, p.nextSession = "", "", ""
		}
	}
	if m.action == "add" || m.action == "import" {
		if d, ok := m.value.(record); ok {
			if id, _ := d["id"].(string); id != "" && p.cfg.Profiles[selected].ID == id {
				p.addedID = id
				if g := p.groupKey(selected); g != "" && len(p.accountGroups(p.names())[g]) > 1 {
					p.focusGroup = g
				} else {
					p.focusGroup = ""
				}
			}
		}
	}
	if m.action == "add" || m.action == "import" || !slices.Contains(p.list(), selected) {
		p.query = ""
	}
	p.selectName(selected)
	if m.action == "reload" {
		p.notice = ""
		return p.refresh(true, false)
	}
	if m.action == "import" && p.filter != "" {
		p.filter = selected
		p.selectName(selected)
	}
	if m.action == "add" {
		d, ok := m.value.(record)
		if !ok || d["id"] == "" || d["id"] != p.cfg.Profiles[selected].ID {
			p.notice = "Workspace changed · refresh before login"
			return nil
		}
		if p.filter != "" {
			p.filter = selected
			p.selectName(selected)
		}
		return p.login(selected, true)
	}
	if m.action == "login" {
		p.notice = "Login finished · verifying identity"
	}
	if m.action == "launch" {
		return p.refreshTargetsByID(p.cfg.Profiles[m.name].ID)
	}
	if m.action == "daemon" || m.action == "login" {
		return p.refresh(false, false)
	}
	return p.refreshMissing()
}

var failures = map[string]string{
	"login":    "Sign-in incomplete · workspace kept · Edit Workspace → Sign in",
	"registry": "Cannot reload registry · check directories and use Commands → Refresh all",
	"default":  "Default unchanged · use Commands → Refresh all",
	"add":      "Cannot create · check name and target directory",
	"import":   "Import failed · check name and existing home",
	"rename":   "Rename failed · check name and stop the daemon",
	"remove":   "Cannot unregister · stop daemon and retry",
	"daemon":   "Daemon action failed · check Codex or active threads",
	"catalog":  "Catalog error · check name, transport and endpoint",
	"settings": "Invalid setting · check value or reset ui.json",
}

type launchCmd struct{ fn func() error }

func (l launchCmd) Run() error {
	if l.fn == nil {
		return errors.New("launch unavailable")
	}
	return l.fn()
}
func (launchCmd) SetStdin(io.Reader)  {}
func (launchCmd) SetStdout(io.Writer) {}
func (launchCmd) SetStderr(io.Writer) {}

// Resume the same registration after native login. An interrupted login never deletes a home.
func (p *pane) signIn(name string) tea.Cmd { return p.login(name, false) }
func (p *pane) login(name string, fresh bool) tea.Cmd {
	pr, ok := p.cfg.Profiles[name]
	if !ok || pr.ID == "" {
		p.notice = "Workspace missing · refresh"
		return nil
	}
	p.working = "login"
	started := false
	return tea.Exec(launchCmd{func() error {
		runner, err := codex.Find()
		if err != nil {
			return err
		}
		runner.Observe = func(int) func(bool) { started = true; return func(bool) {} }
		return config.WithProfile(name, pr, func() error { return runner.Run(pr.CodexHome, "", []string{"login"}) })
	}}, func(err error) tea.Msg {
		if fresh && err != nil && !started {
			// Undo only our new registration. A concurrent edit takes precedence.
			if e := config.Update(func(c *config.Config) error {
				current := c.Profiles[name]
				if current.ID != pr.ID || current.Identity != pr.Identity || current.External {
					return errors.New("registration changed")
				}
				for _, n := range c.Bindings {
					if n == name {
						return errors.New("registration bound")
					}
				}
				delete(c.Profiles, name)
				if c.DefaultProfile == name {
					c.DefaultProfile = ""
				}
				return nil
			}); e == nil {
				cfg, e := config.LoadAvailable()
				return result{action: "loginUnavailable", cfg: cfg, err: e}
			}
		}
		return result{action: "login", name: name, err: err}
	})
}
