package tui

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/pelletier/go-toml/v2"
)

type localProfile struct {
	localIdentity
	sandbox, approval                              string
	model, effort, token, account, key, credential string
	invalid                                        bool
}

func readProfile(pr config.Profile) localProfile { return readLaunch(pr, true) }

// LaunchDefaults is the local, pre-launch view, before project policy or
// explicit passthrough arguments. It never reads credentials.
func LaunchDefaults(pr config.Profile) map[string]any {
	l := readLaunch(pr, false)
	state, sandbox, approval := (report{sandbox: l.sandbox, approval: l.approval}).policies(pr.YOLO)
	if pr.Permission != "" {
		state = "Off · CodXS"
		sandbox, approval = pr.Policy()
	}
	value, source, _ := strings.Cut(state, " · ")
	if l.invalid {
		l.model, l.effort = "", ""
	}
	return map[string]any{"model": cmp.Or(pr.Model, l.model), "effort": cmp.Or(pr.Effort, l.effort), "toml_invalid": l.invalid,
		"yolo": value, "yolo_source": source, "sandbox": sandbox, "approval": approval, "permissions": pr.Mode(), "hub_yolo": pr.YOLO}
}
func readLaunch(pr config.Profile, withIdentity bool) (l localProfile) {
	if pr.CodexHome == "" {
		return
	}
	id, err := config.DirectoryID(pr.CodexHome)
	if err != nil || pr.Identity != "" && pr.Identity != id {
		l.invalid = true
		return
	}
	read := func(n string) ([]byte, error) {
		path := filepath.Join(pr.CodexHome, n)
		st, e := os.Lstat(path)
		if e != nil {
			return nil, e
		}
		if !st.Mode().IsRegular() || st.Size() > 4<<20 {
			return nil, os.ErrInvalid
		}
		return os.ReadFile(path)
	}
	type prefs struct {
		Sandbox     string `toml:"sandbox_mode"`
		Approval    any    `toml:"approval_policy"`
		Permissions string `toml:"default_permissions"`
		Model       string `toml:"model"`
		Effort      string `toml:"model_reasoning_effort"`
	}
	var cfg struct {
		Sandbox     string           `toml:"sandbox_mode"`
		Approval    any              `toml:"approval_policy"`
		Permissions string           `toml:"default_permissions"`
		Model       string           `toml:"model"`
		Effort      string           `toml:"model_reasoning_effort"`
		Store       string           `toml:"cli_auth_credentials_store"`
		Profile     string           `toml:"profile"`
		Profiles    map[string]prefs `toml:"profiles"`
	}
	b, e := read("config.toml")
	if e == nil {
		if toml.Unmarshal(b, &cfg) != nil {
			l.invalid = true
			return
		}
		override, found := cfg.Profiles[cfg.Profile]
		if cfg.Profile != "" && !found {
			l.invalid = true
		}
		l.sandbox = cmp.Or(override.Sandbox, cfg.Sandbox)
		if cmp.Or(override.Permissions, cfg.Permissions) != "" {
			l.sandbox = "Custom"
		}
		policy := override.Approval
		if policy == nil {
			policy = cfg.Approval
		}
		l.approval, _ = policy.(string)
		if l.approval == "" && policy != nil {
			l.approval = "Custom"
		}
		l.model = cmp.Or(override.Model, cfg.Model)
		l.effort = cmp.Or(override.Effort, cfg.Effort)
		if l.invalid {
			l.sandbox, l.approval = "", ""
		}
	} else if !os.IsNotExist(e) {
		l.invalid = true
		return
	}
	if !withIdentity || cfg.Store != "" && cfg.Store != "file" {
		return
	}
	var auth struct {
		Mode   string `json:"auth_mode"`
		Tokens struct {
			ID      string `json:"id_token"`
			Access  string `json:"access_token"`
			Account string `json:"account_id"`
		}
	}
	b, e = read("auth.json")
	if e != nil || json.Unmarshal(b, &auth) != nil || auth.Mode != "" && auth.Mode != "chatgpt" || auth.Tokens.Account == "" || auth.Tokens.Access == "" {
		return
	}
	l.token, l.account = auth.Tokens.Access, auth.Tokens.Account
	l.localIdentity = identityFromTokens(auth.Tokens.ID, l.token, l.account)
	l.credential = fmt.Sprintf("%x", sha256.Sum256([]byte(pr.ID+"\x00"+l.token)))
	l.key = fmt.Sprintf("%x", sha256.Sum256([]byte(pr.ID+"\x00"+id+"\x00"+l.account)))
	return
}

// Reject incomplete windows rather than interpreting missing usage as 100% left.
func validSnapshot(b []byte) bool {
	type window struct {
		Used *int `json:"used_percent"`
	}
	var raw struct {
		Limits []struct{ Primary, Secondary *window }
	}
	if json.Unmarshal(b, &raw) != nil || len(raw.Limits) == 0 {
		return false
	}
	for _, q := range raw.Limits {
		if q.Primary == nil && q.Secondary == nil {
			return false
		}
		for _, w := range []*window{q.Primary, q.Secondary} {
			if w != nil && (w.Used == nil || *w.Used < 0) {
				return false
			}
		}
	}
	return true
}

type snapshot struct {
	Credential string
	Workspace  string
	Plan       string
	Email      string
	At         time.Time
	Limits     []appserver.Quota
	Models     []appserver.Model `json:",omitempty"`
}

func cachePath(key string) string {
	root, e := config.ManagerConfigDir()
	if e != nil || key == "" {
		return ""
	}
	return filepath.Join(root, "limits-"+key+".json")
}
func cached(pr config.Profile) report {
	l := readProfile(pr)
	r := report{localIdentity: l.localIdentity, email: l.address, workspace: l.plan, sandbox: l.sandbox, approval: l.approval, credential: l.credential, id: pr.ID, external: -1, stale: true, key: l.key, model: l.model, effort: l.effort, invalid: l.invalid}
	if l.key == "" {
		return r
	}
	r.auth = "Stored"
	b, e := os.ReadFile(cachePath(l.key))
	var s snapshot
	if e == nil && validSnapshot(b) && json.Unmarshal(b, &s) == nil && !s.At.IsZero() && !s.At.After(time.Now()) && len(s.Limits) > 0 {
		if s.Credential == l.credential {
			r.plan = cmp.Or(workspaceType(s.Plan), l.plan)
			r.workspace = cmp.Or(s.Workspace, r.plan)
			r.email = cmp.Or(s.Email, l.address)
		} else if s.Credential != "" {
			return r
		}
		r.limits, r.at = s.Limits, s.At
		r.models = s.Models
		r.auth = "Signed in · cached"
	}
	return r
}
func storeLimits(r report) bool {
	path := cachePath(r.key)
	if path == "" || r.stale || len(r.limits) == 0 {
		return false
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".limits-*")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(snapshot{Credential: r.credential, Workspace: r.workspace, Plan: r.plan, Email: r.email, At: r.at, Limits: r.limits, Models: r.models})
	return f.Close() == nil && e == nil && os.Rename(f.Name(), path) == nil
}
func inspectProfile(ctx context.Context, call operation, name string, pr config.Profile, scan bool) report {
	r := inspect(call, name, pr.ID, scan)
	l := readProfile(pr)
	r.sandbox, r.approval = l.sandbox, l.approval
	if r.auth != "Signed out" {
		plan := r.plan
		r.localIdentity = l.localIdentity
		r.plan = cmp.Or(plan, l.plan)
		r.email = cmp.Or(r.email, l.address)
		r.workspace = cmp.Or(r.workspace, l.plan)
	}
	r.credential = l.credential
	r.key, r.model, r.effort, r.invalid = l.key, l.model, l.effort, l.invalid
	if l.key == "" {
		return r
	}
	if r.auth == "Unknown" {
		r.auth = "Stored"
	}
	if r.state == "Stopped" {
		limits, e := appserver.QueryTemporary(ctx, l.token, l.account, appserver.QueryFields{Limits: true, Models: true})
		if e != nil {
			if !sameIdentity(pr, r) {
				return cached(pr)
			}
			r.diagnostic = appserver.QueryProblem(e).Error()
			return r
		}
		r.auth = "Signed in · live"
		r.plan = cmp.Or(workspaceType(limits.Plan), l.plan)
		r.workspace = cmp.Or(limits.WorkspaceName, r.plan)
		r.email = cmp.Or(limits.Email, l.address)
		r.models = limits.Models
		byID := map[string]appserver.Quota{}
		for id, s := range limits.RateLimitsByLimitID {
			byID[id] = s.Quota()
		}
		r = withLimits(r, record{"limits": limits.RateLimits.Quota(), "by_id": byID})
	}
	if !sameIdentity(pr, r) {
		return cached(pr)
	}
	if !r.stale && r.auth != "Signed out" && r.auth != "Unknown" {
		r.cacheErr = !storeLimits(r)
	}
	return r
}
func sameIdentity(pr config.Profile, r report) bool {
	current := readProfile(pr)
	return current.key == r.key && current.credential == r.credential
}

// QueryRegistration uses only the temporary transport. Public output never includes an address.
func QueryRegistration(ctx context.Context, pr config.Profile, op string) (record, error) {
	l := readProfile(pr)
	q, e := appserver.QueryTemporary(ctx, l.token, l.account, appserver.QueryFields{Limits: op == "limits", Models: op == "models"})
	if !sameIdentity(pr, report{key: l.key, credential: l.credential}) {
		return nil, os.ErrInvalid
	}
	d := record{"id": pr.ID, "source": "temporary"}
	if op == "models" && len(q.Models) == 0 {
		r := cached(pr)
		if len(r.models) == 0 {
			if e != nil {
				return nil, e
			}
			return nil, os.ErrNotExist
		}
		d["source"] = "cache"
		d["partial"] = true
		d["models"] = r.models
		d["as_of"] = r.at
		return d, nil
	}
	if e != nil {
		return nil, e
	}
	switch op {
	case "models":
		d["models"] = q.Models
	case "account":
		appserver.ProjectAccount(d, &appserver.Account{Type: "chatgpt", PlanType: q.Plan})
	case "limits":
		if !q.ProjectLimits(d) {
			return nil, os.ErrNotExist
		}
	}
	return d, nil
}

// GroupEvidence is private to the current comparison. Never emit the grouping keys.
func GroupEvidence(ctx context.Context, pr config.Profile) (string, string, string, error) {
	l := readProfile(pr)
	q, e := appserver.QueryTemporary(ctx, l.token, l.account, appserver.QueryFields{})
	if e != nil {
		return "", "", "", e
	}
	if !sameIdentity(pr, report{key: l.key, credential: l.credential}) {
		return "", "", "", os.ErrInvalid
	}
	r := report{localIdentity: l.localIdentity, email: q.Email}
	return r.groupID(), l.workspaceID, q.Plan, nil
}
