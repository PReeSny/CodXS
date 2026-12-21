package tui

import (
	"crypto/rand"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/PReeSny/codxs/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

func (p *pane) Update(msg tea.Msg) (tea.Model, tea.Cmd) {

	defer p.clampDocument()
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		var selected string
		if p.document() {
			if menu := p.menu(); p.choice < len(menu) {
				selected = menu[p.choice].value
			}
		}
		p.terminalW, p.terminalH = max(1, m.Width), max(1, m.Height)
		p.w, p.h = min(frameWidth, p.terminalW), min(frameHeight, p.terminalH)
		if selected != "" {
			p.focusDocumentItem(p.menu(), selected)
		}
	case registryRead:
		p.reloading = false
		// A registry read must not replace a newer write or rebase a modal.
		if p.cfg != m.base || p.working != "" {
			return p, nil
		}
		if p.section != 0 || p.mode != "" {
			return p, p.refresh(true, false)
		}
		if m.err != nil {
			p.notice = failures["registry"]
			return p, nil
		}
		return p, p.finish(result{action: "reload", cfg: m.cfg})
	case autoResult:
		p.syncing = false
		if m.err != nil {
			p.notice = "Sync failed · check Shared Resources"
		}
		if m.cfg != nil && m.base == p.cfg && p.working == "" {
			p.cfg.Sharing = m.cfg.Sharing
		}
	case pulse:
		p.now = time.Time(m)
		if p.section == 0 && p.mode == "" && p.working == "" && len(p.cfg.Profiles) > 0 {
			p.refreshActivity()
		}
		auto := p.autoSync()
		d := p.interval()
		if d > 0 && p.now.Sub(p.last) >= d && p.working == "" && p.mode == "" {
			return p, tea.Batch(tick(), auto, p.refresh(true, false))
		}
		if auto != nil {
			return p, tea.Batch(tick(), auto)
		}
		return p, tick()
	case report:
		if p.byID(m.id) == "" {
			delete(p.pending, m.id)
			delete(p.rescan, m.id)
			return p, nil
		}
		if p.notice == "Login finished · verifying identity" && p.cfg.Profiles[p.selected()].ID == m.id {
			p.notice = firstDisplay(m.diagnostic, m.auth, "Refresh to verify login")
		}
		delete(p.pending, m.id)
		old := p.reports[m.id]
		if m.cacheErr {
			p.notice = "Limits updated · cache write failed"
		}
		if m.stale && m.auth != "Signed out" && m.key == old.key && m.credential == old.credential && (m.key != "" || m.pid == 0 || old.pid == m.pid) {
			if !old.at.IsZero() && m.auth != "Signed in · live" {
				m.auth = "Signed in · cached"
			}
			if m.email == "" && m.key != "" {
				m.email = old.email
				m.workspace = old.workspace
				if m.plan == "" {
					m.plan = old.plan
				}
			}
			m.at, m.limits = old.at, old.limits
			if len(m.models) == 0 {
				m.models = old.models
			}
		}
		if p.rescan[m.id] {
			delete(p.rescan, m.id)
			return p, p.refreshTargetsByID(m.id)
		}
		current := ""
		if p.section == 0 {
			current = p.cursorItem()
		}
		p.reports[m.id] = m
		if current != "" {
			// An imported registration can acquire its group only after login.
			if p.addedID != "" && p.cfg.Profiles[current].ID == p.addedID {
				if g := p.groupKey(current); len(p.accountGroups(p.names())[g]) > 1 {
					p.focusGroup = g
					p.addedID = ""
				}
			}
			p.selectName(current)
			if p.mode == "pick" && p.action == "editProfile" && p.target == p.selected() && p.targetGroup == p.groupAtCursor() {
				p.rememberForm()
				p.cancelForm()
			}
		}
	case catalogState:
		delete(p.pending, "catalog")
		if p.catalogAgain {
			p.catalogAgain = false
			return p, p.loadCatalog()
		}
		n := p.selected()
		p.catalog = m
		if p.section == 1 || p.section == 2 {
			p.selectName(n)
		}
		if m.err {
			p.notice = "Cannot read the shared MCP catalog"
		}
	case result:
		return p, p.finish(m)
	case tea.KeyMsg:
		return p, p.key(m)
	case tea.MouseMsg:
		return p, p.mouse(m)
	}
	return p, nil
}
func (p *pane) switchTo(tab int) tea.Cmd {
	if tab == 1 || tab == 2 {
		if (p.section == 0 || p.section == 3) && len(p.parents) > 0 && p.parents[len(p.parents)-1].mode == "palette" {
			parent := p.parents[len(p.parents)-1]
			p.managerParent = &parent
		}
	} else {
		p.managerParent = nil
	}
	p.parents = nil
	n := p.selected()
	if p.section == 0 {
		p.lastProfile, p.lastQuery = p.cursorItem(), p.query
		p.lastID = p.cfg.Profiles[p.lastProfile].ID
	}
	if tab == 0 {
		n = p.lastProfile
		if p.lastID != "" {
			n = p.byID(p.lastID)
		}
		if n == "" {
			n = p.cfg.DefaultProfile
		}
	}
	p.focused = false
	p.field = 0
	p.dry = false
	p.section = (tab + 4) % 4
	p.skills = p.section == 2
	if p.skills || p.section == 1 {
		p.catalog = catalogState{}
		n = ""
	}
	p.query, p.mode, p.notice = "", "", ""
	if p.section == 0 {
		p.query = p.lastQuery
	}
	p.selectName(n)
	if p.section == 0 {
		return p.refreshMissing()
	}
	if p.section == 3 {
		return nil
	}
	return p.refresh(true, false)
}

// A group preview is not a workspace selection.
func (p *pane) hasWorkspace(n string) bool {
	return p.section == 0 && n != "" && p.groupAtCursor() == p.focusGroup
}

func (p *pane) actions() []option {
	n := p.selected()
	var opts []option
	add := func(k, l, a string) { opts = append(opts, option{k, l, a}) }
	switch p.section {
	case 0:
		add("a", "Add account", "addMenu")
		hasAccount := n != "" || p.groupAtCursor() != ""
		if hasAccount {
			add("e", "Edit", "editProfile")
		}
		if p.hasWorkspace(n) {
			add("f", "Set default workspace", "default")
			add("w", "Open in new window", "window")
			add("x", "Remove workspace", "remove")
		}
		if len(p.names()) > 0 {
			add("r", "Refresh all", "all")
		}
	case 1, 2:
		if p.skills {
			add("f2", "MCP servers", "toggle")
			add("a", "Add skill", "create")
		} else {
			add("f2", "Skills", "toggle")
			add("a", "Add server", "create")
		}
		if n != "" {
			if p.skills {
				add("e", "Update package", "edit")
			} else {
				add("e", "Edit endpoint", "edit")
			}
			add("x", "Remove", "drop")
			add("f3", "Inspect", "inspect")
		}
		if p.cfg.Sharing != nil && p.cfg.Sharing.SourceID != "" {
			add("s", "Sync now", "reviewSharing")
		} else {
			add("s", "Reconcile managed catalog", "sync")
		}
		add("f4", "Simulate next catalog operation", "preview")
		add("f5", "Import", "resourceImport")
		add("f6", "Rollback", "rollback")
		add("r", "Refresh all", "all")
	}
	if p.focusGroup == "" {
		add("/", "Search", "search")
	}
	return opts
}
func (p *pane) palette() {
	p.choices = slices.DeleteFunc(p.actions(), func(o option) bool { return o.key == "" || o.value == "toggle" })
	p.begin("palette", "Commands", "", "")
}
func (p *pane) begin(mode, title, action, initial string) {
	p.target = p.selected()
	p.targetID = p.cfg.Profiles[p.target].ID
	p.targetGroup = p.groupAtCursor()
	p.mode, p.caption, p.action = mode, title, action
	p.edit = []rune(initial)
	p.cursor = len(p.edit)
	p.formTop = 0
	p.choice = 0
	if mode == "pick" {
		if current := p.currentValue(); current != "" {
			for j, v := range p.choices {
				if v.value == current {
					p.choice = j
					break
				}
			}
		}
	}
	if p.document() {
		p.selectVisible(p.menu())
	}
	p.notice = ""
}
func (p *pane) menu() []option {
	var out []option
	current := ""
	if p.mode == "pick" && p.action == "review" {
		return p.wrapInfo(p.choices)
	}
	if p.mode == "pick" {
		current = p.currentValue()
	}
	for _, v := range p.choices {
		label := v.label
		if p.mode == "pick" && v.key != "" {
			label = v.key + " " + v.label
		}
		if match(label, string(p.edit)) {
			if v.value != "" && v.value == current {
				v.label += "  ✓"
			}
			out = append(out, v)
		}
	}
	return out
}
func (p *pane) move(d int) {
	if p.mode == "palette" || p.mode == "pick" {
		items := p.menu()
		if p.document() {
			p.moveDocument(items, d)
			return
		}
		p.choice = max(0, min(len(items)-1, p.choice+d))
		return
	}
	if p.welcome() {
		_, opts := p.welcomeMenu()
		p.welcomeChoice = max(0, min(len(opts)-1, p.welcomeChoice+d))
		return
	}
	items := p.list()
	if p.section == 0 && p.focusGroup == "" {
		var rows []int
		groups := p.accountGroups(p.names())
		for j, n := range items {
			if strings.HasPrefix(n, groupPrefix) || len(groups[p.groupKey(n)]) < 2 {
				rows = append(rows, j)
			}
		}
		if len(rows) > 0 {
			p.row = rows[max(0, min(len(rows)-1, slices.Index(rows, p.row)+d))]
		}
		return
	}
	lo, hi := 0, len(items)-1
	if p.focusGroup != "" {
		lo = slices.Index(items, groupPrefix+p.focusGroup) + 1
		hi = lo + len(p.accountGroups(p.names())[p.focusGroup]) - 1
	}
	p.row = max(lo, min(hi, p.row+d))
	p.scroll = 0
}
func (p *pane) key(k tea.KeyMsg) tea.Cmd {
	key := k.String()
	if key == " " && (p.mode == "" || p.mode == "pick" || (p.mode == "palette" && len(p.edit) == 0)) {
		k = tea.KeyMsg{Type: tea.KeyEnter}
		key = "enter"
	}
	if key == "ctrl+c" {
		return tea.Quit
	}
	if p.working != "" {
		return nil
	}
	if p.mode != "" {
		if key == "esc" {
			p.cancelForm()
			return nil
		}
		return p.editKey(k)
	}
	p.parents = nil
	if p.focusGroup != "" {
		switch key {
		case "esc":
			p.leaveAccount()
			return nil
		case "left", "right", "tab", "shift+tab", "1", "2", "h", "l":
			return nil
		}
	}
	if key == "esc" && p.section == 3 && !p.focused && p.query == "" {
		return p.switchTo(0)
	}
	if key == "esc" && p.section == 3 && p.focused {
		p.focused = false
		p.scroll = 0
		return nil
	}
	if key == "esc" && p.query == "" && (p.section == 1 || p.section == 2) {
		if f := p.managerParent; f != nil {
			cmd := p.switchTo(f.section)
			p.parents = []formState{*f}
			p.cancelForm()
			return cmd
		}
		return p.do("sharedMenu")
	}
	if key == "esc" {
		if p.query != "" {
			n := p.cursorItem()
			p.query = ""
			p.selectName(n)
		}
		p.notice = ""
		return nil
	}
	if p.welcome() && key == "enter" {
		_, opts := p.welcomeMenu()
		return p.do(opts[p.welcomeChoice].value)
	}
	if p.section == 3 {
		p.notice = ""
	}
	if p.section == 3 && p.focused {
		fields := p.details(p.w - p.split() - indent)
		switch key {
		case "up", "k":
			p.moveField(-1)
			return nil
		case "down", "j":
			p.moveField(1)
			return nil
		case "tab", "shift+tab", "left", "right", "h", "l", "1", "2":
			return nil
		case "enter":
			if p.field >= 0 && p.field < len(fields) {
				return p.do(fields[p.field].action)
			}
			return nil
		}
	}
	if p.section == 0 && p.focusGroup == "" && key == "i" {
		p.do("addMenu")
		p.choice = 1
		return p.submit()
	}
	switch key {
	case "q", "Q":
		return tea.Quit
	case "enter":
		switch p.section {
		case 0:
			if p.selected() != "" {
				return p.run()
			}
			if p.groupAtCursor() != "" {
				return p.openAccount()
			}
		case 3:
			return p.do("setting")
		}
	case "1":
		if p.focused {
			return nil
		}
		return p.switchTo(0)
	case "2":
		if p.focused {
			return nil
		}
		return p.switchTo(3)
	case "left", "right":
		return nil
	case "shift+tab", "tab", "h", "l":
		if p.section != 0 && p.section != 3 {
			return nil
		}
		if p.section == 0 {
			return p.switchTo(3)
		}
		return p.switchTo(0)
	case "up", "k":
		p.move(-1)
	case "down", "j":
		p.move(1)
	case "home", "g":
		p.move(-max(3, len(p.list())))
	case "end", "G":
		p.move(max(3, len(p.list())))
	case "pgdown":
		if p.section == 0 {
			p.move(max(1, p.height()/3))
			return nil
		}
		p.scroll = min(max(0, len(p.details(p.w-p.split()-indent))-p.height()), p.scroll+max(1, p.h-7))
	case "pgup":
		if p.section == 0 {
			p.move(-max(1, p.height()/3))
			return nil
		}
		p.scroll = max(0, p.scroll-max(1, p.h-7))
	case "?":
		p.palette()
	default:
		if p.section == 0 && (key == "E" || key == "W") {
			key = strings.ToLower(key)
		}
		for _, o := range p.actions() {
			if o.key != "" && o.key == key {
				return p.do(o.value)
			}
		}
	}
	return nil
}
func (p *pane) editKey(k tea.KeyMsg) tea.Cmd {
	if k.Type == tea.KeySpace && len(k.Runes) == 0 {
		k.Runes = []rune{' '}
	}
	if k.String() == "tab" || k.String() == "shift+tab" {
		return nil
	}
	if (p.mode == "pick" || p.mode == "palette") && (k.String() == "left" || k.String() == "right") {
		return nil
	}
	if p.document() && p.action != "recipient" {
		switch k.String() {
		case "up", "down", "ctrl+k", "ctrl+j", "enter":
		default:
			return nil
		}
	}
	switch k.String() {
	case "enter":
		return p.submit()
	case "up", "ctrl+k":
		if p.mode == "pick" || p.mode == "palette" {
			p.move(-1)
		}
		return nil
	case "down", "ctrl+j":
		if p.mode == "pick" || p.mode == "palette" {
			p.move(1)
		}
		return nil
	case "left":
		p.cursor = max(0, p.cursor-1)
	case "right":
		p.cursor = min(len(p.edit), p.cursor+1)
	case "home", "ctrl+a":
		p.cursor = 0
	case "end", "ctrl+e":
		p.cursor = len(p.edit)
	case "backspace", "ctrl+h":
		if p.cursor > 0 {
			p.cursor--
			p.edit = slices.Delete(p.edit, p.cursor, p.cursor+1)
		}
	case "delete":
		if p.cursor < len(p.edit) {
			p.edit = slices.Delete(p.edit, p.cursor, p.cursor+1)
		}
	case "ctrl+u":
		p.edit = nil
		p.cursor = 0
	default:
		for _, r := range k.Runes {
			if (unicode.IsPrint(r) || r == 0x200d) && len(p.edit) < 2048 {
				p.edit = slices.Insert(p.edit, p.cursor, r)
				p.cursor++
			}
		}
	}
	p.choice = 0
	if p.document() {
		p.formTop = 0
		p.selectVisible(p.menu())
	}
	if p.mode == "search" {
		anchor := p.target
		if p.targetGroup != "" && anchor == "" {
			anchor = groupPrefix + p.targetGroup
		}
		p.query = string(p.edit)
		p.selectName(anchor)
	}
	return nil
}
func (p *pane) submit() tea.Cmd {
	name := p.selected()
	value := strings.TrimSpace(string(p.edit))
	mode, action := p.mode, p.action
	if mode != "search" && (name != p.target || p.targetID != p.cfg.Profiles[name].ID || p.targetGroup != p.groupAtCursor()) {
		p.mode = ""
		p.notice = "Selection changed · review and retry"
		return nil
	}
	switch mode {
	case "palette", "pick":
		items := p.menu()
		if p.choice >= len(items) || p.document() && (p.choice < p.formTop || p.choice >= p.formTop+p.height()) {
			return nil
		}
		v := items[p.choice].value
		if v == "" {
			return nil
		}
		if action == "confirmImport" {
			return p.confirmChoice(v)
		}
		p.rememberForm()
		p.mode = ""
		switch action {
		case "nativeMenu", "chooseHome":
			return p.do(v)
		case "selectValue":
			if v == p.currentValue() {
				p.cancelForm()
				p.mode = ""
				return nil
			}
			switch p.settingKey {
			case "email":
				return p.apply("settings", "settings", "email", v)
			default:
				return p.apply("sharing", "sharing", p.settingKey, v)
			}
		case "fallback":
			if v == "replace" {
				target := p.selected()
				if target != "" && p.cfg.Profiles[target].ID == p.fallbackID {
					p.nextSession = "replace"
					return p.runWorkspace(target)
				}
			}
			return nil
		case "adminTarget":
			return p.adminTarget(v)
		case "adminInfo":
			if v == "stop" {
				p.begin("confirm", "Stop daemon for "+p.workspaceLabel(p.adminName)+"? Type yes", "adminStop", "")
				return nil
			}
			return p.apply("adminChange", "daemon", "start", p.adminName)
		case "recipient":
			p.first = p.byID(v)
			if p.first == "" {
				p.cancelForm()
				p.notice = "Workspace changed · reopen Share with"
				return nil
			}
			p.recipientID = v
			state, op := p.recipient(p.first)
			if op == "include" || op == "exclude" {
				return p.apply("sharing", "sharing", "recipient", p.first, strings.ToLower(onOff(op == "include")))
			}
			if op == "" {
				p.cancelForm()
				p.notice = "Destination changed · reopen Share with"
				return nil
			}
			p.choices = []option{{"", state, ""}}
			p.choices = append(p.choices, option{"", map[string]string{"authorize": "Authorize distribution", "revoke": "Revoke authorization"}[op], op})
			p.begin("pick", "Share with · "+p.workspaceLabel(p.first), "recipientInfo", "")
			if op == "revoke" {
				p.notice = "Revoking stops future copies. Existing resources stay in place."
			} else {
				p.notice = "Allow future copies to this external workspace."
			}
			return nil
		case "recipientInfo":
			if _, op := p.recipient(p.first); op != v || p.cfg.Profiles[p.first].ID != p.recipientID {
				p.cancelForm()
				return nil
			}
			prompt := "Authorize distribution to "
			if v == "revoke" {
				prompt = "Revoke future copies to "
			}
			p.begin("confirm", prompt+p.workspaceLabel(p.first)+"? Type yes", v, "")
			if v == "revoke" {
				p.notice = "Existing resources will be kept."
			}
			return nil
		case "source":
			return p.apply("sharing", "sharing", "source", v)
		case "review":
			if verb, n, ok := strings.Cut(v, "/"); ok {
				p.first = n
				switch verb {
				case "manage":
					p.choices = nil
					labels := p.sharingLabels()
					for _, name := range p.orderedNames() {
						ip := p.instructionPlans[name]
						if ip.Remove {
							p.choices = append(p.choices, option{"", "Remove shared instructions · " + labels[name], "remove/" + name})
						}
						if ip.Undo {
							p.choices = append(p.choices, option{"", "Undo last instruction change · " + labels[name], "rollback/" + name})
						}
					}
					p.begin("pick", "Global Instructions", "review", "")
					p.notice = "Automatic updates pause for the selected workspace."
				case "keep":
					if p.instructionPlans[n].Keep {
						return p.apply("sharing", "sharing", "sync", p.review, "--keep-instructions", n)
					}
					p.sharedMenu()
					p.notice = "Local changes kept"
				case "diff":
					old, next := p.instructionPlans[n].Differences()
					p.choices = nil
					for _, part := range []struct{ sign, text string }{{"-", old}, {"+", next}} {
						if part.text == "" {
							continue
						}
						for _, line := range strings.Split(strings.TrimSuffix(part.text, "\n"), "\n") {
							p.choices = append(p.choices, option{part.sign, clean(line), ""})
						}
					}
					p.begin("pick", "View differences · "+p.sharingLabels()[n], "review", "")
					p.notice = "− Current block   + Proposed block"
				default:
					label := map[string]string{"adopt": "Adopt existing instructions", "prepend": "Share above personal instructions", "restore": "Restore shared instructions", "remove": "Remove shared instructions", "rollback": "Undo last instruction change"}[verb]
					p.begin("confirm", label+" · "+p.sharingLabels()[n]+"? Type yes", "instruction-"+verb, "")
					p.notice = "Only the shared block will change."
					if verb == "adopt" {
						p.notice = "Identical text becomes shared. Future updates replace it."
					}
					if verb == "prepend" {
						p.notice = "All existing text stays personal below the shared block."
					}
				}
			} else if v == "preferSource" {
				p.begin("confirm", "Replace conflicting shared definitions from source? Type yes", "preferSource", "")
			} else if v == "approve" {
				p.begin("confirm", "Apply changes · type yes", "approve", "")
			} else {
				p.mode = "pick"
			}
			return nil
		}
		if mode == "palette" || action == "editProfile" || action == "addMenu" {
			return p.do(v)
		}
		return p.apply(action, action, name, v)
	case "search":
		p.mode = ""
		return nil
	case "confirm":
		if value != "yes" {
			p.notice = "Type yes to confirm or Esc to cancel"
			return nil
		}
	default:
		if action == "accountName" {
			return p.saveAccountName(value)
		}
		if action == "label" && (value == "--clear" || len(value) > 96 || strings.Contains(value, "@")) {
			p.notice = "Use a name without @ (maximum 96 bytes) or leave blank to reset"
			return nil
		}
		if value == "" && action == "label" {
			value = "--clear"
		}
		if value == "" {
			p.notice = "Value required"
			return nil
		}
	}
	if action == "create" || action == "resourceImport" {
		p.rememberForm()
	}
	p.mode = ""
	switch action {
	case "adminStop":
		return p.apply("adminChange", "daemon", "stop", p.adminName)
	case "label":
		return p.apply(action, "workspace", action, name, value)
	case "instruction-adopt", "instruction-prepend", "instruction-restore", "instruction-remove", "instruction-rollback":
		return p.apply("sharing", "sharing", "sync", p.review, "--"+strings.TrimPrefix(action, "instruction-")+"-instructions", p.first)
	case "preferSource":
		return p.apply("sharing", "sharing", "sync", p.review, "--prefer-source")
	case "authorize", "revoke":
		if _, op := p.recipient(p.first); op != action || p.cfg.Profiles[p.first].ID != p.recipientID {
			p.notice = "Recipient changed · review again"
			return nil
		}
		return p.apply("sharing", "sharing", "recipient", p.first, strings.ToLower(onOff(action == "authorize")))
	case "approve":
		return p.apply("sharing", "sharing", "sync", p.review)
	case "rename":
		return p.apply(action, action, name, value)
	case "home":
		p.mode = "input"
		return p.reviewHome(value, "")
	case "nativePath":
		return p.repair(value)
	case "remove":
		return p.apply("remove", "remove", name)
	case "stop":
		return p.apply("daemon", "daemon", "stop", name)
	case "create":
		p.first = value
		hint := endpointHint
		if p.skills {
			hint = "Skill directory with SKILL.md"
		}
		p.begin("input", hint, "endpoint", "")
	case "endpoint":
		return p.resource("create", p.first, value)
	case "edit":
		return p.resource("edit", name, value)
	case "drop":
		return p.resource("drop", name)
	case "resourceImport":
		p.first = value
		hint := "TOML or JSON file"
		if p.skills {
			hint = "Skill directory with SKILL.md"
		}
		p.begin("input", hint, "importPath", "")
	case "importPath":
		return p.resource("import", p.first, value)
	case "rollback":
		return p.resource("rollback")
	case "reset":
		return p.apply("settings", "settings", "reset")
	case "settings":
		name = p.settingKey
		if config.DefaultUI().Set(name, value) != nil {
			p.mode = "input"
			p.notice = "Invalid value · " + fieldHelp["option/"+name]
			return nil
		}
		return p.apply("settings", "settings", name, value)
	}
	return nil
}

const endpointHint = `HTTP URL or ["command","arg"] · no secrets`

func (p *pane) do(a string) tea.Cmd {
	if ref, ok := strings.CutPrefix(a, "member/"); ok {
		g := p.groupAtCursor()
		members := []string{p.selected()}
		if g != "" {
			members = p.accountGroups(p.names())[g]
		}
		for _, n := range members {
			if n == "" || p.workspaceRef(n) != ref {
				continue
			}
			if g != "" && p.focusGroup == "" {
				p.focusWorkspaces(g)
			}
			p.selectName(n)
			p.editWorkspace()
			return nil
		}
		p.notice = "Workspace changed · select again"
		return nil
	}
	if v, ok := strings.CutPrefix(a, "share/"); ok {
		return p.changeSharing(v)
	}
	if key, ok := strings.CutPrefix(a, "option/"); ok {
		return p.changeSetting(key)
	}
	if i := slices.Index(sections, a); i >= 0 {
		return p.switchTo(i)
	}
	n := p.selected()
	pr := p.cfg.Profiles[n]
	confirm := func(prompt string) { p.begin("confirm", prompt+" · type yes", a, "") }
	switch a {
	case "palette":
		p.palette()
	case "window":
		if !p.hasWorkspace(n) {
			return nil
		}
		p.nextSession = "window"
		return p.runWorkspace(n)
	case "sharedMenu":
		previous := p.section
		p.switchTo(3)
		if previous == 1 || previous == 2 {
			p.field = 7 + previous
		}
		p.selectName("Shared Resources")
		p.sharedMenu()
	case "login":
		return p.signIn(n)
	case "accountName":
		p.first = p.currentAccountKey()
		p.begin("input", "Rename account", a, p.publicText(p.cfg.AccountNames[p.first]))
		p.notice = "Leave blank to restore the original name"
	case "label":
		p.begin("input", "Rename workspace", a, p.publicText(pr.DisplayName))
		p.notice = "Leave blank to restore the original name"
	case "search":
		if len(p.parents) == 0 {
			p.target, p.targetGroup = p.selected(), p.groupAtCursor()
			p.rememberForm()
		}
		p.focused = false
		p.begin("search", "Search "+sections[p.section], "", p.query)
	case "editProfile":
		p.editProfile()
	case "all":
		if p.section == 0 {
			return p.reload()
		}
		return p.loadCatalog()
	case "scan":
		return p.refresh(false, true)
	case "start":
		return p.apply("daemon", "daemon", "start", n)
	case "stop":
		confirm("Stop daemon for " + p.workspaceLabel(n) + "?")
	case "default":
		if p.hasWorkspace(n) {
			return p.apply("default", "default", n)
		}
		return nil
	case "rename":
		p.begin("input", "Rename CLI name · "+n, "rename", n)
	case "remove":
		confirm("Remove " + p.workspaceLabel(n) + " from CodXS and keep files?")
	case "skip":
		if err := config.Update(func(c *config.Config) error { c.SkipSetup = true; return nil }); err != nil {
			p.notice = "Could not save preference"
			return nil
		}
		p.cfg.SkipSetup = true
		p.setup = setupState{}
		p.welcomeChoice = 0
		return nil
	case "detect":
		return p.repair("")
	case "selectNative":
		p.begin("input", "Trusted codex.exe · full path", "nativePath", "")
		p.notice = "Only select a trusted file. CodXS will run it with --version."
	case "found", "rediscover":
		return p.chooseHome(a == "rediscover")
	case "home0", "home1":
		i := 0
		if a == "home1" {
			i = 1
		}
		if i < len(p.setup.homes) {
			h := p.setup.homes[i]
			return p.reviewHome(h.path, h.id)
		}
	case "addMenu":
		p.choices = append(slices.Clone(onboarding), option{"", "Detect existing setup", "rediscover"})
		p.begin("pick", "Add account", "addMenu", "")
	case "add":
		if p.call != nil && !nativeReady() {
			p.nativeMenu()
			return nil
		}
		return p.apply("add", "add", "account-"+strings.ToLower(rand.Text()[:10]))
	case "import":
		p.first = "account-" + strings.ToLower(rand.Text()[:10])
		p.begin("input", "Import existing account · Codex home folder", "home", "")
		p.notice = "Reference an existing folder. Files stay in place."
	case "setting":
		if p.focused {
			fields := p.details(p.w - p.split() - indent)
			if p.field >= 0 && p.field < len(fields) {
				return p.do(fields[p.field].action)
			}
			return nil
		}
		if n == "Shared Resources" {
			p.field = 2
			p.sharedMenu()
			return nil
		}
		if len(settingGroups[n]) > 0 {
			p.focused = true
			p.field = 0
			p.scroll = 0
		}
	case "create":
		title := "New shared server name"
		if p.skills {
			title = "Skill name matching SKILL.md"
		}
		p.begin("input", title, "create", "")
	case "edit":
		hint := endpointHint
		if p.skills {
			hint = "Updated skill directory"
		}
		p.begin("input", hint, "edit", "")
	case "drop":
		confirm("Remove " + n + " from catalog?")
	case "reviewSharing":
		p.do("sharedMenu")
		p.field = 8
		return p.changeSharing("preview")
	case "sync":
		return p.resource("sync")
	case "toggle":
		return p.switchTo(3 - p.section)
	case "preview":
		p.dry = !p.dry
		p.notice = ""
	case "resourceImport":
		p.begin("input", "Resource name to import", "resourceImport", "")
	case "inspect":
		return p.apply("inspect", p.kind(), "inspect", n)
	case "rollback":
		confirm("Undo latest " + p.kind() + " change?")
	}
	return nil
}
func (p *pane) run() tea.Cmd {
	return p.runWorkspace(p.selected())
}
func (p *pane) runWorkspace(n string) tea.Cmd {
	if n == "" || p.cfg.Profiles[n].ID == "" || n != p.selected() {
		p.nextSession = ""
		p.notice = "Select a workspace"
		return nil
	}
	id := p.cfg.Profiles[n].ID
	prefs := p.cfg.Profiles[n].Preferences
	fn := p.launch
	pr := p.cfg.Profiles[n]
	seen := p.reports[id]
	g := p.groupKey(n)
	isolated := g != "" && len(p.accountGroups(p.names())[g]) > 1
	p.fallbackID = id
	p.working = "launch"
	mode := firstDisplay(p.nextSession, p.settings["session"], "replace")
	p.nextSession = ""
	ctx := p.ctx
	run := func() error {
		current := readProfile(pr)
		if current.invalid {
			return LaunchIssue("config")
		}
		if prefs.Mode() == "inherited" && (current.approval != seen.approval || current.sandbox != seen.sandbox) {
			return LaunchIssue("changed")
		}
		if current.key != seen.key || current.credential != seen.credential {
			return LaunchIssue("identity")
		}
		if mode != "replace" {
			return openTerminal(ctx, mode, n, pr)
		}
		return fn(n, id, prefs, isolated)
	}
	done := func(err error) tea.Msg {
		r := result{action: "launch", name: n, err: err}
		if mode != "replace" {
			r.action = "detached"
		}
		return r
	}
	if mode != "replace" {
		return func() tea.Msg { return done(run()) }
	}
	return tea.Exec(launchCmd{run}, done)
}
func (p *pane) selectValue(key, title string) {
	p.settingKey = key
	values := []string{"off", "on"}
	if key == "email" {
		values = []string{"masked", "full", "hidden"}
	}
	p.choices = nil
	for _, v := range values {
		label := strings.ToUpper(v[:1]) + v[1:]
		p.choices = append(p.choices, option{"", label, v})
	}
	p.begin("pick", title, "selectValue", "")
}
func (p *pane) savedValue() string {
	s := p.cfg.Sharing
	var on bool
	switch p.settingKey {
	case "email":
		return p.settings["email"]
	case "enabled":
		on = s != nil && !s.Disabled
	case "mcp":
		on = s != nil && s.MCP
	case "instructions":
		on = s != nil && s.Instructions
	case "skills":
		on = s != nil && s.Skills
	case "auto":
		on = s != nil && s.Auto
	}
	return strings.ToLower(onOff(on))
}
func (p *pane) changeSetting(n string) tea.Cmd {
	p.settingKey = n
	switch n {
	case "native":
		p.nativeMenu()
		return nil
	case "email":
		p.selectValue(n, settingNames[n])
		return nil
	case "default", "instances", "diagnostics", "daemon", "installation":
		return p.adminSetting(n)
	}
	if n == "reset" {
		p.begin("confirm", "Reset interface? Type yes", "reset", "")
		return nil
	}
	if n == "" || n == "keys" {
		return nil
	}
	p.begin("input", fieldHelp["option/"+n], "settings", p.settings[n])
	return nil
}

func (p *pane) currentValue() string {
	switch p.action {
	case "selectValue":
		return p.savedValue()
	case "source":
		return firstDisplay(p.cfg.SharingSource(), "--clear")
	case "adminTarget":
		if p.settingKey == "default" {
			return firstDisplay(p.cfg.DefaultProfile, "--clear")
		}

	}
	return ""
}
