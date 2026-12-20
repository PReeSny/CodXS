package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/charmbracelet/lipgloss"
)

const groupPrefix = "\x00"

func (p *pane) accountGroups(names []string) map[string][]string {
	members := map[string][]string{}
	for _, n := range names {
		if g := p.groupKey(n); g != "" {
			members[g] = append(members[g], n)
		}
	}
	// A repeated workspace is ambiguous. Keep every registration independently selectable.
	for g, names := range members {
		if !strings.HasPrefix(g, groupPrefix) {
			continue
		}
		ids := map[string]bool{}
		for _, n := range names {
			id := p.reports[p.cfg.Profiles[n].ID].workspaceID
			if ids[id] {
				delete(members, g)
				break
			}
			ids[id] = true
		}
	}
	return members
}

func compareNames(a, b string) int {
	return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}

// Sort whole accounts first. Members share their account key even when an
// explicit group contains registrations with different email addresses.
func (p *pane) orderedNames() []string {
	names := config.SortedProfileNames(p.cfg)
	groups := p.accountGroups(names)
	type order struct {
		account, group, workspace, id string
		rank                          int
	}
	keys := make(map[string]order, len(names))
	for _, n := range names {
		pr := p.cfg.Profiles[n]
		r := p.reports[pr.ID]
		group := p.groupKey(n)
		title := p.cfg.AccountNames[p.accountKey(n)]
		if len(groups[group]) < 2 {
			group = pr.ID
		} else if pr.Group != "" {
			title = cmp.Or(title, pr.Group)
		} else {
			group = openingKey(group)
		}
		rank := 2
		switch r.plan {
		case "Personal":
			rank = 0
		case "Business":
			rank = 1
		}
		account := cmp.Or(title, r.email)
		workspace := cmp.Or(pr.DisplayName, p.workspaceName(n))
		if account == "" || workspace == "" {
			fallback := p.fallbackName(n)
			account = cmp.Or(account, fallback)
			workspace = cmp.Or(workspace, fallback)
		}
		keys[n] = order{account: strings.ToLower(account), group: group, workspace: strings.ToLower(workspace), id: pr.ID, rank: rank}
	}
	slices.SortFunc(names, func(a, b string) int {
		x, y := keys[a], keys[b]
		return cmp.Or(strings.Compare(x.account, y.account), strings.Compare(x.group, y.group), cmp.Compare(x.rank, y.rank), strings.Compare(x.workspace, y.workspace), strings.Compare(x.id, y.id))
	})
	return names
}

func (p *pane) accounts() []string {
	names := p.names()
	members := p.accountGroups(names)
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		g := p.groupKey(n)
		if len(members[g]) < 2 {
			out = append(out, n)
			continue
		}
		if seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, groupPrefix+g)
		out = append(out, members[g]...)
	}
	return out
}
func (p *pane) groupAtCursor() string {
	if p.section != 0 {
		return ""
	}
	items := p.list()
	if p.row >= len(items) || p.row < 0 {
		return ""
	}
	n := items[p.row]
	if strings.HasPrefix(n, groupPrefix) {
		return n[1:]
	}
	g := p.groupKey(n)
	if slices.Contains(items, groupPrefix+g) {
		return g
	}
	return ""
}
func (p *pane) leaveAccount() {
	g := p.focusGroup
	p.query, p.accountQuery = p.accountQuery, ""
	p.focusGroup, p.nextSession, p.notice = "", "", ""
	p.selectName(groupPrefix + g)
}

func (p *pane) focusWorkspaces(g string) {
	names := p.accountGroups(p.names())[g]
	if g == "" || len(names) < 2 {
		return
	}
	p.accountQuery = p.query
	p.query, p.notice = "", ""
	p.focusGroup = g
	target := names[0]
	last := p.cfg.AccountOpenings[openingKey(g)].Last
	for _, n := range names {
		if p.workspaceRef(n) == last {
			target = n
			break
		}
	}
	p.selectName(target)
}

func displayEmail(email, mode string) string {
	user, domain, ok := strings.Cut(email, "@")
	if !ok || user == "" || domain == "" || strings.ContainsAny(domain, "@ \r\n") {
		return ""
	}
	switch mode {
	case "full":
		return clean(email)
	case "masked":
		return string([]rune(clean(user))[0]) + "•••@" + clean(domain)
	}
	return ""
}

func (p *pane) cachedLimits(r report) bool {
	return !r.at.IsZero() && (r.stale || p.interval() > 0 && p.now.Sub(r.at) > 2*p.interval())
}

func (p *pane) quotaCell(r report, minutes int64, now time.Time, w int) (string, string) {
	if len(r.limits) == 0 {
		return "—", ""
	}
	q := r.limits[0]
	for _, x := range []*appserver.Window{q.Primary, q.Secondary} {
		if x == nil || x.Minutes == nil || *x.Minutes != minutes {
			continue
		}
		left := max(0, min(100, 100-x.Used))
		bar := p.usageBar(left, w)
		if x.Reset == nil {
			return bar, "—"
		}
		d := time.Unix(*x.Reset, 0).Sub(now)
		if d <= 0 {
			return bar, "Due"
		}
		m := int((d + time.Minute - 1) / time.Minute)
		if m >= 1440 {
			return bar, fmt.Sprintf("%dd %dh", m/1440, m/60%24)
		}
		if m < 60 {
			return bar, fmt.Sprintf("%dm", m)
		}
		return bar, fmt.Sprintf("%dh %02dm", m/60, m%60)
	}
	return "—", ""
}

type block struct{ idx, y, h int }

// Measure the same rows for centering, scrolling and mouse hit testing.
func (p *pane) accountBlocks(items []string, gap, h int) ([]block, int) {
	blocks := make([]block, 0, len(items))
	y := 0
	for idx, n := range items {
		size := min(3, h)
		if strings.HasPrefix(n, groupPrefix) {
			size = 1
		}
		if idx > 0 {
			space := gap
			if strings.HasPrefix(items[idx-1], groupPrefix) && p.groupKey(n) == items[idx-1][1:] {
				space = min(1, gap)
			}
			y += space
		}
		blocks = append(blocks, block{idx, y, size})
		y += size
	}
	return blocks, y
}
func (p *pane) accountLayout(items []string) []block {
	h := p.height()
	gap := p.spacing()
	blocks, y := p.accountBlocks(items, gap, h)
	for gap > 0 && y > h {
		gap--
		blocks, y = p.accountBlocks(items, gap, h)
	}
	if len(blocks) == 0 {
		return nil
	}
	first := 0
	selected := blocks[min(max(0, p.row), len(blocks)-1)]
	for selected.y+selected.h-blocks[first].y > h {
		first++
	}
	shift := -blocks[first].y
	visible := blocks[first:first]
	for _, b := range blocks[first:] {
		b.y += shift
		if b.y+b.h > h {
			break
		}
		visible = append(visible, b)
	}
	return visible
}

var onboarding = []option{{"", "Sign in to Codex", "add"}, {"", "Import existing account", "import"}}

func (p *pane) welcome() bool { return p.section == 0 && p.query == "" && len(p.cfg.Profiles) == 0 }
func (p *pane) accountTable(i inks) (string, []string) {
	items := p.list()
	head := i.paint(i.normal, "", p.w)
	if p.query != "" {
		head = i.paint(i.muted, "   / "+p.query, p.w)
	}
	rows := make([]string, p.height())
	for j := range rows {
		rows[j] = i.paint(i.normal, "", p.w)
	}
	if len(items) == 0 {
		if p.welcome() {
			title, opts := p.welcomeMenu()
			head = i.paint(i.bold, "   "+title, p.w)
			for j := range rows {
				idx := j + p.welcomeTop()
				if idx >= len(opts) {
					break
				}
				rows[j] = i.control(opts[idx].label, p.w, idx == p.welcomeChoice)
			}
			return head, rows
		}
		msg := "No matching account"
		if p.query != "" {
			msg = "No matches · Esc to clear"
		}
		rows[0] = i.paint(i.muted, "   "+msg, p.w)
		return head, rows
	}
	width := p.w
	visible := p.accountLayout(items)
	seen := map[string]int{}
	labels := map[string]int{}
	for _, n := range items {
		r := p.reports[p.cfg.Profiles[n].ID]
		labels[displayEmail(r.email, p.settings["email"])]++
		if r.groupID() != "" {
			seen[r.groupID()+"/"+r.workspaceID]++
		}
	}
	groups := p.accountGroups(p.names())
	depth := min(6, max(3, width-32))
	base := i
	for index, b := range visible {
		n := items[b.idx]
		i := base
		child := !strings.HasPrefix(n, groupPrefix) && len(groups[p.groupKey(n)]) > 1
		selected := b.idx == p.row
		if !selected {
			dim := p.dim(i)
			i.normal, i.muted = dim, dim
		}

		if strings.HasPrefix(n, groupPrefix) {
			g := n[1:]
			count := fmt.Sprintf("  [%d]", len(groups[g]))
			used := width - lipgloss.Width(count)
			title := strings.TrimRight(fit(p.groupTitle(g), used-indent), " ")
			if p.focusGroup == "" {
				rows[b.y] = i.control(title+count, width, selected)
			} else {
				rows[b.y] = i.paint(i.normal, "   "+title+count, width)
			}
			continue
		}
		pr := p.cfg.Profiles[n]
		r := p.reports[pr.ID]
		g := p.groupKey(n)
		parent := slices.Index(items, groupPrefix+g)
		grouped := g != "" && parent >= 0
		email := displayEmail(r.email, p.settings["email"])
		label := firstDisplay(email, p.publicText(pr.DisplayName), p.fallbackName(n))
		rowLeft, inner := "", width
		if grouped {
			guide := i.paint(i.muted, strings.Repeat(" ", min(depth-1, indent+1))+"│", depth)
			rowLeft += guide
			inner -= depth

			if b.y > 0 && index > 0 && b.y > visible[index-1].y+visible[index-1].h {
				for k := visible[index-1].y + visible[index-1].h; k < b.y; k++ {
					rows[k] = rowLeft + i.paint(i.normal, "", inner)
				}
			}
			label = p.memberLabel(n)
			if parent < visible[0].idx && email != "" {
				label = email + " · " + label
			}
		} else {
			alias := p.publicText(p.cfg.AccountNames[p.accountKey(n)])
			if r.plan != "" {
				label = p.memberLabel(n)
				if email != "" {
					label = email + " · " + label
				}
			} else if email != "" && (pr.DisplayName != "" || labels[email] > 1) {
				label += " · " + firstDisplay(p.publicText(pr.DisplayName), p.fallbackName(n))
			}
			if alias != "" {
				if email == "" && pr.DisplayName == "" && r.plan == "" {
					label = alias
				} else {
					label = alias + " · " + label
				}
			}
			if r.plan == "" && strings.HasPrefix(n, "account-") && p.workspaceName(n) != "" && !strings.Contains(label, p.workspaceName(n)) {
				label += " · " + p.workspaceName(n)
			}
			if seen[r.groupID()+"/"+r.workspaceID] > 1 {
				label = "Duplicate · " + p.fallbackName(n) + " · " + label
			}
		}
		ref := p.workspaceRef(n)
		badges := ""
		if n == p.cfg.DefaultProfile {
			badges += " ★"
		}
		if ref == p.cfg.LastWorkspace {
			badges += " Last used"
		}
		if r.auth == "Signed out" {
			label += " · Signed out"
		}
		running := ""
		if p.active[ref] {
			running = "  Running"
			if inner-lipgloss.Width(badges+running) < 8 {
				badges = strings.Replace(badges, " Last used", " Last", 1)
				if inner-lipgloss.Width(badges+running) < 6 {
					badges = strings.Replace(badges, " Last", "", 1)
				}
			}
		}
		nameWidth := max(0, inner-lipgloss.Width(badges+running))
		name := i.paint(i.normal, "   "+label, nameWidth)
		if !child && p.focusGroup == "" || child && p.focusGroup == g {
			name = i.control(label, nameWidth, selected)
		}
		rows[b.y] = rowLeft + name + i.muted.Render(badges) + i.normal.Render(running)
		if b.h < 2 {
			continue
		}
		if !grouped && len(groups) > 0 && width >= 42 {
			rowLeft += i.paint(i.normal, "", depth)
			inner -= depth
		}
		half := inner / 2
		var bars, times string
		for j, minutes := range []int64{300, 10080} {
			title := []string{"5 Hours", "Weekly"}[j]
			if inner < 56 {
				title = []string{"5h", "7d"}[j]
			}
			col := half + j*(inner%2)
			indent := min(3, max(0, col-11))
			lead := strings.Repeat(" ", indent) + title + " "
			if inner >= 56 && j == 1 {
				lead += " "
			}
			bar, reset := p.quotaCell(r, minutes, p.now, col-len(lead)+1)
			if b.h == 2 && reset != "" {
				parts := strings.Fields(bar)
				bar = parts[len(parts)-1] + " " + reset
			}
			barText := i.paint(i.normal, bar, col-len(lead))
			if empty := strings.Count(bar, "░"); empty > 0 {
				track := strings.Repeat("░", empty)
				filled, percent, _ := strings.Cut(bar, track)
				barText = i.normal.Render(filled) + i.muted.Render(track) + i.paint(i.normal, percent, col-len(lead)-lipgloss.Width(filled)-empty)
			}
			bars += i.paint(i.muted, lead, len(lead)) + barText

			if j == 0 && p.cachedLimits(r) {
				if len(lead)+len(reset)+9 <= col {
					reset += " · Cached"
				} else if len(lead)+6 <= col {
					reset = "Cached"
				}
			}
			times += i.paint(i.muted, strings.Repeat(" ", len(lead))+reset, col)
		}
		rows[b.y+1] = rowLeft + bars
		if b.h > 2 {
			rows[b.y+2] = rowLeft + times
		}
	}
	return head, rows
}
