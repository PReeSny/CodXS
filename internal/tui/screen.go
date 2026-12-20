package tui

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/PReeSny/codxs/internal/config"
)

// The account table and all menus share the same centered frame.
const (
	frameWidth  = 88
	frameHeight = 20
	indent      = 3
	contentTop  = 3
	footerRows  = 2
)

type inks struct {
	normal, muted, active, bold lipgloss.Style
}

func (p *pane) inks() inks {
	colors := firstDisplay(p.colors, config.DefaultUI()["colors"])
	if p.settings["theme"] == "Custom" {
		colors = p.settings["colors"]
	}
	c := strings.Fields(colors)
	style := p.renderer.NewStyle()
	muted := style
	native := p.settings["background"] != "solid"
	if !native {
		style = style.Background(lipgloss.Color(c[0]))
	}
	automatic := native && p.settings["theme"] == "Monochrome"
	if automatic && p.backdrop == light {
		c[1], c[2] = "#171717", "#505050"
	}
	// With no reliable reply, inherit the host foreground and background.
	if !automatic || p.backdrop != unknown {
		style = style.Foreground(lipgloss.Color(c[1]))
		muted = style.Foreground(lipgloss.Color(c[2]))
	}
	active := style.Bold(true)
	if p.settings["selection"] == "underline" {
		active = active.Underline(true).UnderlineSpaces(false)
	}
	return inks{style, muted, active, style.Bold(true)}
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) && r != 0x200d {
			return ' '
		}
		return r
	}, s)
}
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(clean(s), w, "…")
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}
func (i inks) paint(style lipgloss.Style, s string, w int) string {
	cell := fit(s, w)
	if name, tail, ok := strings.Cut(cell, " (Business)"); ok {
		return style.Render(name) + style.Bold(false).Foreground(i.muted.GetForeground()).Render(" (Business)") + style.Render(tail)
	}
	return style.Render(cell)
}

// The same three cells precede controls and static rows in each column.
func (i inks) control(text string, width int, selected bool) string {
	if selected {
		return i.paint(i.active, " › "+text, width)
	}
	return i.muted.Render(" · ") + i.paint(i.normal, text, width-indent)
}

func (p *pane) split() int            { return min(p.w/2, max(indent+len("Shared Resources")+1, p.w*35/100)) }
func (p *pane) height() int           { return max(1, p.h-contentTop-footerRows) }
func offset(pos, count, rows int) int { return max(0, min(count-rows, pos-rows/2)) }
func (p *pane) tabs() []string {
	if p.w < 44 {
		return []string{" Accounts ", " Settings"}
	}
	return []string{"  Accounts  ", "  Settings"}
}
func (p *pane) brand() string {
	if p.w >= 44 {
		return "   CodXS   "
	}
	return ""
}
func (p *pane) dim(i inks) lipgloss.Style {
	if p.settings["theme"] == "Monochrome" && (p.settings["background"] == "solid" || p.backdrop != unknown) {
		return i.muted.Foreground(lipgloss.Color("#898989"))
	}
	return i.muted.Faint(true)
}
func (p *pane) tabsStart() int {
	return max(len(p.brand()), p.w-len(strings.Join(p.tabs(), "")))
}
func (p *pane) header(i inks) string {
	text := i.bold.Render(p.brand())
	text += i.paint(i.normal, "", p.tabsStart()-lipgloss.Width(text))
	for j, tab := range p.tabs() {
		style := i.muted
		if (j == 0) == (p.section == 0) {
			style = i.active
		}
		text += style.Render(tab)
	}
	return text + i.paint(i.normal, "", p.w-lipgloss.Width(text))
}

type line struct {
	text, action, second string

	dim, bold bool
}

func (p *pane) details(w int) []line {
	var rows []line
	add := func(s string) { rows = append(rows, line{text: s}) }
	dim := func(s string) { rows = append(rows, line{text: s, dim: true}) }
	title := func(s string) { rows = append(rows, line{text: s, bold: true}) }
	n := p.selected()
	switch p.section {
	case 0:
		return nil
	case 1, 2:
		title(firstDisplay(n, "Shared catalog"))
		if n == "" {
			dim("One catalog for all workspaces")
		}
		add("")
		dim("WORKSPACE SYNC")
		for _, s := range p.catalog.status[n] {
			add(s)
		}
		if len(p.catalog.status[n]) == 0 {
			dim("No registered workspaces")
		}
		add("")
		if p.cfg.Sharing != nil && p.cfg.Sharing.SourceID != "" {
			dim("External workspaces · see Shared Resources")
		} else {
			dim("External homes stay untouched")
		}
	case 3:
		if n == "Shared Resources" {
			dim(p.shareStatus())
			add("")
			return append(rows, p.resourceOptions()...)
		}
		for _, key := range settingGroups[n] {
			rows = append(rows, p.settingLabel(key))
		}
		return rows
	}
	add("")
	var last bool
	for _, a := range p.actions() {
		switch a.value {
		case "create", "edit", "sync", "reviewSharing", "setting":
		default:
			continue
		}
		text := fit(a.key, 6) + a.label
		if w >= 54 && last {
			prev := &rows[len(rows)-1]
			prev.text = fit(prev.text, w/2) + text
			prev.second = a.value
			last = false
		} else {
			rows = append(rows, line{text: text, action: a.value, dim: true})
			last = true
		}
	}
	return rows
}

// Share the same row geometry for painting, scrolling and hit testing.
type menuGrid struct{ start, top, step int }

func (p *pane) grid(count, pos, h int) menuGrid {
	step := p.spacing()
	if count > 1 && (count-1)*step >= h {
		step = max(1, min(step, (h-1)/(count-1)))
	}
	if count > h && h >= 12 {
		step = min(2, p.spacing())
	}
	capacity := max(1, (h+step-1)/step)
	return menuGrid{offset(pos, count, capacity), 0, step}
}
func (g menuGrid) at(y int) int {
	if y < g.top || (y-g.top)%g.step != 0 {
		return -1
	}
	return g.start + (y-g.top)/g.step
}
func (p *pane) categoryGrid(count int) menuGrid {
	list := p.grid(count, p.row, p.height())
	if p.section == 3 {
		list.top = min(list.top, p.grid(len(p.details(p.w-p.split()-indent)), p.field, p.height()).top)
	}
	return list
}
func (p *pane) moveField(delta int) {
	rows := p.details(p.w - p.split() - indent)
	for i := p.field + delta; i >= 0 && i < len(rows); i += delta {
		if rows[i].action != "" {
			p.field = i
			return
		}
	}
}

func (p *pane) detailGrid(count int) menuGrid {
	if p.section == 3 {
		layout := p.grid(count, p.field, p.height())
		layout.top = min(layout.top, p.grid(len(p.list()), p.row, p.height()).top)
		return layout
	}
	return menuGrid{min(p.scroll, max(0, count-p.height())), 0, 1}
}
func (p *pane) body(i inks) []string {
	items := p.list()
	left, right := p.split(), p.w-p.split()
	list := p.categoryGrid(len(items))
	rows := p.details(right - indent)
	details := p.detailGrid(len(rows))
	lines := make([]string, p.height())
	for j := range lines {
		category := i.paint(i.normal, "", left)
		if idx := list.at(j); idx >= 0 && idx < len(items) {
			category = i.control(items[idx], left-1, idx == p.row && !p.focused) + i.normal.Render(" ")
		} else if j == 0 && len(items) == 0 {
			category = i.paint(i.muted, "   Empty", left)
		}
		field := i.paint(i.normal, "", right)
		if at := details.at(j); at >= 0 && at < len(rows) {
			row := rows[at]
			if row.action != "" {
				field = i.control(row.text, right, p.focused && at == p.field)
			} else {
				style := i.normal
				if row.dim {
					style = i.muted
				} else if row.bold {
					style = i.bold
				}
				field = i.paint(style, "   "+row.text, right)
			}
		}
		lines[j] = category + field
	}
	return lines
}

// Insert a heading in the visual grid only. Selection and history index actual options.
type formGrid struct {
	menuGrid
	heading int
}

func (p *pane) formLayout(menu []option) formGrid {
	count, pos, heading := len(menu), p.choice, -1
	if p.document() {
		return formGrid{menuGrid{p.formTop, 0, 1}, heading}
	}
	if p.mode == "pick" && p.action == "editProfile" && p.height() > 2 {
		for j, o := range menu {
			if strings.HasPrefix(o.value, "member/") {
				heading = j
				count++
				if pos >= heading {
					pos++
				}
				break
			}
		}
	}
	return formGrid{p.grid(count, pos, p.height()), heading}
}
func (g formGrid) optionAt(y int) int {
	idx := g.at(y)
	if g.heading >= 0 && idx >= g.heading {
		if idx == g.heading {
			return -1
		}
		idx--
	}
	return idx
}

func (p *pane) wrapInfo(items []option) []option {
	width := p.w - indent
	col := valueColumn(width)
	var out []option
	for _, o := range items {
		if o.key == "" || o.value != "" {
			out = append(out, o)
			continue
		}
		key := o.key
		for _, v := range strings.Split(ansi.Wrap(clean(o.label), max(4, width-col), ""), "\n") {
			out = append(out, option{key, v, ""})
			key = " "
		}
	}
	return out
}

// A document can contain actions, but its text never receives focus.
func (p *pane) document() bool {
	return p.mode == "pick" && (p.action == "confirmImport" || p.action == "adminInfo" || p.action == "review" || p.action == "recipient" || p.action == "recipientInfo")
}

func (p *pane) clampDocument() {
	if !p.document() {
		return
	}
	menu := p.menu()
	p.formTop = min(p.formTop, max(0, len(menu)-p.height()))
	if p.choice < p.formTop || p.choice >= min(len(menu), p.formTop+p.height()) || menu[p.choice].value == "" {
		p.selectVisible(menu)
	}
}

func (p *pane) selectVisible(menu []option) {
	p.choice = len(menu)
	for j := p.formTop; j < min(len(menu), p.formTop+p.height()); j++ {
		if menu[j].value != "" {
			p.choice = j
			break
		}
	}
}

func (p *pane) moveDocument(menu []option, d int) {
	end := min(len(menu), p.formTop+p.height())
	if p.choice < end {
		for j := p.choice + d; j >= p.formTop && j < end; j += d {
			if menu[j].value != "" {
				p.choice = j
				return
			}
		}
	}
	top := max(0, min(len(menu)-p.height(), p.formTop+d))
	if top == p.formTop {
		return
	}
	p.formTop = top
	edge := top
	if d > 0 {
		edge = top + p.height() - 1
	}
	if edge < len(menu) && menu[edge].value != "" {
		p.choice = edge
		return
	}
	if p.choice < top || p.choice >= top+p.height() || p.choice >= len(menu) {
		p.selectVisible(menu)
	}
}

func (o option) inset() int {
	if strings.HasPrefix(o.value, "member/") {
		return indent
	}
	return 0
}

func (p *pane) optionText(opt option) string {
	if p.mode == "palette" {
		return fit(opt.key, 8) + opt.label
	}
	if opt.key == "" {
		return opt.label
	}
	return selectorRow("", opt.key, opt.label, p.w-indent).text
}

func (p *pane) form(i inks) []string {
	lines := make([]string, p.height())
	for j := range lines {
		lines[j] = i.paint(i.normal, "", p.w)
	}
	if p.mode != "palette" && p.mode != "pick" {
		lines[0] = p.inputLine(i)
		return lines
	}
	menu := p.menu()
	layout := p.formLayout(menu)
	for j := range lines {
		if layout.heading >= 0 && layout.at(j) == layout.heading {
			lines[j] = i.paint(i.bold, "   Workspaces", p.w)
			continue
		}
		idx := layout.optionAt(j)
		if idx < 0 || idx >= len(menu) {
			continue
		}
		opt := menu[idx]
		label := p.optionText(opt)
		if opt.value != "" {
			lines[j] = i.paint(i.normal, "", opt.inset()) + i.control(label, p.w-opt.inset(), idx == p.choice)
		} else {
			style := i.normal
			if opt.key == "" {
				style = i.bold
			}
			lines[j] = i.paint(style, "   "+label, p.w)
		}
	}
	if len(menu) == 0 {
		lines[0] = i.paint(i.muted, "   No matches", p.w)
	}
	return lines
}

func (p *pane) inputLine(i inks) string {
	before := string(p.edit[:p.cursor])
	before = ansi.TruncateLeft(before, max(0, lipgloss.Width(before)-p.w+6), "")
	return i.paint(i.active, "   "+before+"▏"+string(p.edit[p.cursor:]), p.w)
}

const footerGap = "   "

func (p *pane) footerActions() []option {
	if p.mode != "" || p.working != "" {
		return nil
	}
	var actions []option
	for _, action := range p.actions() {
		switch action.value {
		case "addMenu", "editProfile":
		case "default":
			action.label = "Default"
		case "window":
			action.label = "New window"
		case "remove":
			action.label = "Remove"
		case "search":
			if p.section != 1 && p.section != 2 {
				continue
			}
		default:
			continue
		}
		actions = append(actions, action)
	}
	actions = append(actions, option{"?", "Commands", "palette"})
	// Retain Commands and whole labels when the terminal is narrow.
	for len(actions) > 1 && lipgloss.Width(footerText(actions)) > p.w-indent {
		actions = actions[1:]
	}
	return actions
}
func footerText(actions []option) string {
	var labels []string
	for _, a := range actions {
		labels = append(labels, a.key+" "+a.label)
	}
	return strings.Join(labels, footerGap)
}

func (p *pane) View() string {
	i := p.inks()
	if p.h < 7 || p.w < 24 {
		if p.w < 21 {
			return i.paint(i.normal, "Resize", p.w)
		}
		return i.paint(i.normal, "Resize · Ctrl+C exits", p.w)
	}
	left := p.split()
	label := "   " + sections[p.section]
	if p.section == 0 {
		label = ""
	}
	if p.query != "" {
		label = "   / " + p.query
	}
	hint := []string{"", "Shared catalog", "Shared skills", "Preferences"}[p.section]
	if (p.section == 1 || p.section == 2) && len(p.details(p.w-left-indent)) > p.height() {
		hint += "    PgUp/Dn"
	}
	heading := i.paint(i.muted, label, left) + i.paint(i.muted, "   "+hint, p.w-left)
	var body []string
	if p.mode != "" && p.mode != "search" {
		body = p.form(i)
	} else if p.section == 0 {
		heading, body = p.accountTable(i)
	} else {
		body = p.body(i)
	}
	status := p.notice
	if (p.section == 1 || p.section == 2) && p.dry {
		status = "Simulate next catalog operation · F4 cancels"
	}
	footer := footerText(p.footerActions())
	if p.focused && p.mode == "" && status == "" {
		status = "↑↓ Move    Esc Categories"
		rows := p.details(p.w - left - indent)
		if p.field >= 0 && p.field < len(rows) {
			status = firstDisplay(fieldHelp[rows[p.field].action], status)
		}
	}

	if p.mode != "" {
		footer = p.menuFooter()
		if p.mode == "search" {
			status = "Search  /  " + string(p.edit[:p.cursor]) + "▏" + string(p.edit[p.cursor:])
		} else {
			heading = i.paint(i.bold, "   "+p.caption, p.w)
		}
	} else if p.working != "" {
		status = "Working · " + p.working + "…"
	} else if status == "" && (p.reloading || len(p.pending) > 0) {
		status = "Refreshing…"
	}

	filter := i.paint(i.normal, "", p.w)
	if p.mode == "palette" || p.mode == "pick" && len(p.edit) > 0 {
		filter = p.inputLine(i)
	}
	lines := []string{p.header(i), heading, filter}
	lines = append(lines, body...)
	lines = append(lines, i.paint(i.muted, "   "+status, p.w), p.renderFooter(i, footer))
	x, y := p.origin()
	width, height := max(p.w, p.terminalW), max(p.h, p.terminalH)
	if width != p.w || height != p.h {
		blank := i.paint(i.normal, "", width)
		margin := i.paint(i.normal, "", x)
		end := i.paint(i.normal, "", width-p.w-x)
		padded := make([]string, height)
		for j := range padded {
			if j < y || j >= y+p.h {
				padded[j] = blank
				continue
			}
			padded[j] = margin + lines[j-y] + end
		}
		lines = padded
	}
	return strings.Join(lines, "\n")
}
func (p *pane) origin() (int, int) {
	if p.settings["alignment"] == "left" {
		return 0, max(0, (p.terminalH-p.h)/2)
	}
	return max(0, (p.terminalW-p.w)/2), max(0, (p.terminalH-p.h)/2)
}
func (p *pane) mouse(m tea.MouseMsg) tea.Cmd {
	x, y := p.origin()
	m.X -= x
	m.Y -= y
	if p.h < 7 || p.w < 24 || m.X < 0 || m.Y < 0 || m.X >= p.w || m.Y >= p.h {
		return nil
	}
	if p.working != "" {
		return nil
	}
	if p.mode == "" {
		p.parents = nil
	}
	if p.mode != "" && m.Button == tea.MouseButtonLeft && m.Action == tea.MouseActionPress && m.Y == p.h-1 {
		return p.menuFooterClick(m.X)
	}
	if m.Button == tea.MouseButtonWheelDown || m.Button == tea.MouseButtonWheelUp {
		d := 1
		if m.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		if p.section == 3 && p.mode == "" && p.focused {
			p.moveField(d)
		} else if p.section != 0 && p.mode == "" && m.X >= p.split() {
			p.scroll = max(0, min(max(0, len(p.details(p.w-p.split()-indent))-p.height()), p.scroll+d*2))
		} else if p.mode == "" || p.mode == "palette" || p.mode == "pick" {
			p.move(d)
		}
		return nil
	}
	if m.Button != tea.MouseButtonLeft || m.Action != tea.MouseActionPress {
		return nil
	}
	if p.mode == "palette" || p.mode == "pick" {
		menu := p.menu()
		idx := p.formLayout(menu).optionAt(m.Y - contentTop)
		if m.Y >= contentTop && m.Y < contentTop+p.height() && idx >= 0 && idx < len(menu) {
			opt := menu[idx]
			if opt.value == "" {
				return nil
			}
			label := p.optionText(opt)
			start := opt.inset() + indent + len(label) - len(strings.TrimLeft(label, " "))
			if m.X == opt.inset()+1 || (m.X >= start && m.X < opt.inset()+indent+lipgloss.Width(strings.TrimRight(label, " "))) {
				p.choice = idx
				return p.submit()
			}
		}
		return nil
	}
	if p.mode != "" {
		return nil
	}
	if m.Y == 0 && p.focusGroup == "" && !p.focused && (p.section == 0 || p.section == 3) {
		x := p.tabsStart()
		for j, s := range p.tabs() {
			if m.X >= x && m.X < x+len(s) {
				return p.switchTo(j * 3)
			}
			x += len(s)
		}
		return nil
	}
	if m.Y == p.h-1 {
		actions := p.footerActions()
		start := indent
		for _, a := range actions {
			end := start + lipgloss.Width(a.key+" "+a.label)
			if m.X >= start && m.X < end {
				return p.do(a.value)
			}
			start = end + len(footerGap)
		}
		return nil
	}
	j := m.Y - contentTop
	if j < 0 || j >= p.height() {
		return nil
	}
	if p.section == 0 {
		if p.welcome() {
			_, onboarding := p.welcomeMenu()
			idx := j + p.welcomeTop()
			if idx >= 0 && idx < len(onboarding) && m.X < 3+lipgloss.Width(onboarding[idx].label) {
				p.welcomeChoice = idx
				return p.do(onboarding[idx].value)
			}
			return nil
		}
		items := p.list()
		for _, b := range p.accountLayout(items) {
			if j >= b.y && j < b.y+b.h {
				n := items[b.idx]
				if p.focusGroup != "" {
					if strings.HasPrefix(n, groupPrefix) || p.groupKey(n) != p.focusGroup {
						return nil
					}
				} else if strings.HasPrefix(n, groupPrefix) {
					p.row = b.idx
					if m.X < 3 {
						p.focusWorkspaces(n[1:])
					}
					return nil
				} else if len(p.accountGroups(p.names())[p.groupKey(n)]) > 1 {
					return nil
				}
				p.row = b.idx
				break
			}
		}
		return nil
	}
	if m.X < p.split() {
		items := p.list()
		list := p.categoryGrid(len(items))
		idx := list.at(j)
		if idx >= 0 && idx < len(items) {
			if p.section == 3 && m.X >= 3+lipgloss.Width(items[idx]) {
				return nil
			}
			if p.section == 3 {
				p.focused = false
				p.field = 0
			}
			if p.row == idx && p.section == 3 {
				return p.do("setting")
			}
			p.row = idx
			p.scroll = 0
		}
	} else {
		rows := p.details(p.w - p.split() - indent)
		details := p.detailGrid(len(rows))
		idx := details.at(j)
		if idx >= 0 && idx < len(rows) && rows[idx].action != "" {
			row := rows[idx]
			col := m.X - p.split() - indent
			if col == 1-indent {
				col = 0
			}
			action, text := row.action, row.text
			if row.second != "" {
				half := (p.w - p.split() - indent) / 2

				if col >= half {
					col -= half
					action = row.second
					text = ansi.TruncateLeft(text, half, "")
				} else {
					text = ansi.Truncate(text, half, "")
				}
			}
			if col >= 0 && col < lipgloss.Width(strings.TrimRight(text, " ")) {
				if p.section == 3 {
					p.focused = true
					p.field = idx
					return p.key(tea.KeyMsg{Type: tea.KeyEnter})
				}
				return p.do(action)
			}
		}
	}
	return nil
}

func (p *pane) menuFooter() string {
	if p.mode == "palette" {
		return ""
	}
	if p.mode == "pick" {
		items := p.menu()
		if p.choice >= len(items) || items[p.choice].value == "" {
			if p.document() && len(items) > p.height() {
				return "↑ ↓ Scroll   Esc Back"
			}
			return "Esc  Back"
		}
		return "Select    Esc  Back"
	}
	return "Accept     Esc  Cancel"
}
func (p *pane) menuFooterClick(x int) tea.Cmd {
	label := p.menuFooter()
	x -= indent
	if x < 0 || x >= lipgloss.Width(label) {
		return nil
	}
	if x >= lipgloss.Width(strings.Split(label, "Esc")[0]) {
		return p.key(tea.KeyMsg{Type: tea.KeyEsc})
	}
	if x >= lipgloss.Width(strings.TrimSpace(strings.Split(label, "Esc")[0])) {
		return nil
	}
	if strings.HasPrefix(label, "↑ ↓") {
		if x == 0 {
			p.move(-1)
		} else if x == 2 {
			p.move(1)
		}
		return nil
	}
	return p.key(tea.KeyMsg{Type: tea.KeyEnter})
}

// Style the same plain labels that define mouse hit areas.
func (p *pane) renderFooter(i inks, text string) string {
	start := indent
	line := i.paint(i.normal, "", start)
	if p.mode == "" {
		for j, a := range p.footerActions() {
			if j > 0 {
				line += i.normal.Render(footerGap)
			}
			line += i.bold.Render(a.key) + i.muted.Render(" "+a.label)
		}
	} else {
		for _, word := range strings.SplitAfter(text, " ") {
			token := strings.TrimSpace(word)
			style := i.muted
			switch token {
			case "Esc", "←", "→":
				style = i.bold
			}
			line += style.Render(word)
		}
	}
	if lipgloss.Width(line) > p.w {
		return ansi.Truncate(line, p.w, "")
	}
	return line + i.paint(i.normal, "", p.w-lipgloss.Width(line))
}

var fieldHelp = map[string]string{
	"share/enabled":      "Distribute settings from one workspace. Turning off also resets auto sync.",
	"share/source":       "Choose the workspace where you manage shared resources.",
	"share/recipients":   "Choose which imported workspaces may receive settings.",
	"share/mcp":          "Share compatible MCP settings without logins or credentials.",
	"share/skills":       "Share compatible skill packages. Keep local changes.",
	"share/instructions": "Share global Codex instructions across workspaces.",
	"share/auto":         "Request automatic sync after you review and approve the changes.",
	"share/preview":      "Review the changes first. Nothing is applied until you confirm.",
	"option/email":       "Choose full, masked or hidden email addresses across CodXS.",
	"option/default":     "Choose the workspace opened by codxs open.",
	"option/diagnostics": "Check workspace folders and the Codex installation.",
	"option/reset":       "Reset interface preferences. Keep your accounts.",
}
