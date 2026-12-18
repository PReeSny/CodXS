package tui

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PReeSny/codxs/internal/config"
)

// Display hints only. Never use decoded claims for authorization or routing.
type localIdentity struct{ person, workspaceID, address, plan string }
type nativeClaims struct {
	Email    string `json:"email"`
	Verified bool   `json:"email_verified"`
	Auth     struct {
		User    string `json:"chatgpt_user_id"`
		Account string `json:"chatgpt_account_id"`
		Plan    string `json:"chatgpt_plan_type"`
	} `json:"https://api.openai.com/auth"`
}

func identityFromTokens(id, access, workspace string) localIdentity {
	decode := func(token string) (v nativeClaims) {
		parts := strings.Split(token, ".")
		if len(parts) != 3 {
			return
		}
		b, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil || json.Unmarshal(b, &v) != nil {
			return nativeClaims{}
		}
		return
	}
	a, b := decode(id), decode(access)
	if workspace == "" || !a.Verified || a.Auth.Account != workspace || b.Auth.Account != workspace || a.Auth.User == "" || a.Auth.User != b.Auth.User || displayEmail(a.Email, "full") == "" {
		return localIdentity{}
	}
	plan := workspaceType(a.Auth.Plan)
	return localIdentity{person: fmt.Sprintf("%x", sha256.Sum256([]byte(a.Auth.User+"\x00"+strings.ToLower(a.Email)))), workspaceID: workspace, address: a.Email, plan: plan}
}

// Only native plan metadata determines the workspace type.
func workspaceType(plan string) string {
	switch strings.ToLower(plan) {
	case "team", "business":
		return "Business"
	case "personal", "free", "go", "plus", "pro":
		return "Personal"
	case "enterprise":
		return "Enterprise"
	}
	return ""
}

func (r report) groupID() string {
	if r.person == "" || r.workspaceID == "" || r.email == "" || !strings.EqualFold(r.address, r.email) {
		return ""
	}
	return groupPrefix + r.person
}

func (p *pane) groupKey(n string) string {
	pr := p.cfg.Profiles[n]
	if pr.Group != "" {
		return pr.Group
	}
	return p.reports[pr.ID].groupID()
}

func (p *pane) groupTitle(g string) string {
	alias := p.publicText(p.cfg.AccountNames[openingKey(g)])
	if !strings.HasPrefix(g, groupPrefix) {
		return firstDisplay(alias, p.publicText(g))
	}
	for j, n := range p.names() {
		if p.groupKey(n) == g {
			pr := p.cfg.Profiles[n]
			r := p.reports[pr.ID]
			email := displayEmail(r.email, p.settings["email"])
			if alias != "" && email != "" {
				return alias + " · " + email
			}
			return firstDisplay(alias, email, fmt.Sprintf("Account %d", j+1))
		}
	}
	return "Account"
}
func (p *pane) accountMatch(n string) bool {
	if strings.HasPrefix(n, groupPrefix) {
		return match(p.groupTitle(n[1:]), p.query)
	}
	pr := p.cfg.Profiles[n]
	r := p.reports[pr.ID]
	return match(p.publicText(p.cfg.AccountNames[p.accountKey(n)]), p.query) || match(p.fallbackName(n), p.query) || match(p.publicText(pr.DisplayName), p.query) || match(displayEmail(r.email, p.settings["email"]), p.query) || match(p.workspaceName(n), p.query) || match(p.publicText(pr.Group), p.query)
}
func (r report) policies(codxs bool) (string, string, string) {
	if codxs {
		return "On · CodXS", "danger-full-access", "never"
	}
	sandbox, approval := firstDisplay(r.sandbox, "Unknown"), firstDisplay(r.approval, "Unknown")
	state := "Unknown"
	if sandbox == "danger-full-access" && approval == "never" {
		state = "On · TOML"
	} else if sandbox == "workspace-write" || sandbox == "read-only" || approval == "on-request" || approval == "on-failure" || approval == "untrusted" {
		state = "Off · TOML"
	}
	return state, sandbox, approval
}

// Labels never participate in routing. Even two identical masked addresses
// retain different registration names and IDs in the option values.
var addressInLabel = regexp.MustCompile(`[^\s@]+@[^\s@]+`)

func (p *pane) publicText(v string) string {
	if p.settings["email"] == "full" || !strings.Contains(v, "@") {
		return clean(v)
	}
	return strings.TrimSpace(addressInLabel.ReplaceAllStringFunc(clean(v), func(email string) string { return displayEmail(email, p.settings["email"]) }))
}

func (p *pane) fallbackName(n string) string {
	if n == "" {
		return "None"
	}
	if !strings.HasPrefix(strings.ToLower(n), "account-") {
		return p.publicText(n)
	}
	return fmt.Sprintf("Account %d", 1+slices.Index(config.SortedProfileNames(p.cfg), n))
}

func (p *pane) workspaceName(n string) string {
	pr := p.cfg.Profiles[n]
	r := p.reports[pr.ID]
	if r.plan == "Personal" {
		return "Personal"
	}
	w := p.publicText(r.workspace)
	if strings.EqualFold(r.workspace, r.email) || strings.EqualFold(w, n) && strings.HasPrefix(n, "account-") {
		w = ""
	}
	if w == "" {
		return p.publicText(r.plan)
	}
	return w
}

func (p *pane) memberLabel(n string) string {
	label := p.memberName(n)
	g := p.groupKey(n)
	if g != "" {
		for other := range p.cfg.Profiles {
			if n != other && p.groupKey(other) == g && p.memberName(other) == label {
				return label + " · " + p.fallbackName(n)
			}
		}
	}
	return label
}

func (p *pane) memberName(n string) string {
	pr := p.cfg.Profiles[n]
	label := p.publicText(pr.DisplayName)
	w := p.workspaceName(n)
	switch p.reports[pr.ID].plan {
	case "Personal":
		return firstDisplay(label, "Personal")
	case "Business":
		if label != "" {
			return label + " (Business)"
		}
		if w != "" && w != "Business" {
			return w + " (Business)"
		}
		return "Business"
	}
	return firstDisplay(label, w, p.fallbackName(n))
}

func (p *pane) workspaceLabel(n string) string {
	if n == "" {
		return "None"
	}
	pr, ok := p.cfg.Profiles[n]
	if !ok {
		return "Unavailable"
	}
	r := p.reports[pr.ID]
	email := displayEmail(r.email, p.settings["email"])
	g := p.groupKey(n)
	members := p.accountGroups(config.SortedProfileNames(p.cfg))[g]
	grouped := len(members) > 1
	account := email
	if pr.Group != "" && grouped {
		account = p.groupTitle(g)
		if email != "" {
			account += " · " + email
		}
	}
	if alias := p.publicText(p.cfg.AccountNames[p.accountKey(n)]); alias != "" && (!grouped || pr.Group == "") {
		account = alias
		if email != "" {
			account += " · " + email
		}
	}
	if grouped && account == "" {
		account = p.groupTitle(g)
	}
	if account == "" && pr.DisplayName == "" {
		account = p.fallbackName(n)
	}
	if !grouped && email != "" {
		for other, profile := range p.cfg.Profiles {
			if other != n && displayEmail(p.reports[profile.ID].email, p.settings["email"]) == email && p.publicText(profile.DisplayName) == p.publicText(pr.DisplayName) && p.workspaceName(other) == p.workspaceName(n) {
				account += " · " + p.fallbackName(n)
				break
			}
		}
	}
	member := p.memberLabel(n)
	if account != "" && (pr.DisplayName != "" || p.workspaceName(n) != "" || grouped) {
		if account == member {
			return account
		}
		return account + " · " + member
	}
	return firstDisplay(account, member)
}
