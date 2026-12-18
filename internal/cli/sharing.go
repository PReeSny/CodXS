package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
)

func (a *App) sharing(args []string) int {
	if len(args) == 0 {
		args = []string{"status"}
	}
	op := args[0]
	arity := map[string]int{"enabled": 2, "recipient": 3, "status": 1, "source": 2, "mcp": 2, "skills": 2, "auto": 2, "preview": 1, "sync": 2}
	preferSource := op == "sync" && len(args) == 3 && args[2] == "--prefer-source" && args[1] != "auto"
	if len(args) != arity[op] && !preferSource {
		return 2
	}
	if op == "recipient" && args[2] != "on" && args[2] != "off" {
		return 2
	}
	if (op == "enabled" || op == "mcp" || op == "skills" || op == "auto") && args[1] != "on" && args[1] != "off" {
		return 2
	}
	readOnly := op == "status" || op == "preview" || a.preview
	failed := false
	err := a.transaction(readOnly, func(c *config.Config) error {
		if c.Sharing == nil {
			c.Sharing = &config.Sharing{Disabled: op == "status" || op == "enabled"}
		}
		s := c.Sharing
		switch op {
		case "enabled":
			disabled := args[1] == "off"
			if s.Disabled != disabled {
				s.Disabled = disabled
				s.Auto = false
				s.Approved = false
				s.Status = "Preview required"
			}
		case "recipient":
			pr, ok := c.Profiles[args[1]]
			if !ok || pr.ID == "" || pr.External && pr.Identity == "" || pr.ID == s.SourceID || c.SharingSource() == "" {
				return sharedmcp.ErrConflict
			}
			enabled := args[2] == "on"
			entries := &s.Recipients
			if !pr.External {
				entries = &s.Excluded
				enabled = !enabled
			}
			if enabled != (*entries)[pr.ID] {
				if enabled {
					if *entries == nil {
						*entries = map[string]bool{}
					}
					(*entries)[pr.ID] = true
				} else {
					delete(*entries, pr.ID)
				}
				s.Approved = false
				s.Status = "Preview required"
			}
		case "source":
			id := ""
			if args[1] != "--clear" {
				pr, ok := c.Profiles[args[1]]
				if !ok || pr.ID == "" {
					return sharedmcp.ErrMissing
				}
				id = pr.ID
			}
			if id != s.SourceID {
				s.SourceID = id
				s.Recipients = nil
				s.Published = nil
				s.Last = ""
				s.Approved = false
				s.Status = "Preview required"
			}
		case "auto":
			s.Auto = args[1] == "on"
		case "mcp", "skills":
			flag := &s.MCP
			if op == "skills" {
				flag = &s.Skills
			}
			value := args[1] == "on"
			if *flag != value {
				*flag = value
				s.Approved = false
				s.Status = "Preview required"
			}
		}
		source := c.SharingSource()
		if source == "" && s.SourceID != "" {
			s.Status = "Source unavailable"
			s.Approved = false
		}
		recipients, excluded := []string{}, []string{}
		for _, n := range config.SortedProfileNames(c) {
			if !c.Profiles[n].External && n != source && s.Excluded[c.Profiles[n].ID] {
				excluded = append(excluded, n)
			}
			if s.Recipients[c.Profiles[n].ID] {
				recipients = append(recipients, n)
			}
		}
		out := object{"enabled": !s.Disabled, "recipients": recipients, "excluded": excluded, "source": source, "source_id": s.SourceID, "mcp": s.MCP, "skills": s.Skills, "auto": s.Auto, "approved": s.Approved, "status": s.Status, "last_sync": s.Last}
		a.result = out
		if op != "preview" && op != "sync" {
			return nil
		}
		if s.Disabled || source == "" || (!s.MCP && !s.Skills) {
			return sharedmcp.ErrMissing
		}
		root, e := config.SharedCodexHome()
		if e != nil {
			return e
		}
		auto := op == "sync" && args[1] == "auto"
		if auto && (!s.Auto || !s.Approved) {
			return sharedmcp.ErrConflict
		}
		e = sharedmcp.Locked(root, func(cat *sharedmcp.Catalog) error {
			before, _ := json.Marshal(cat)
			plan, e := cat.MergeSource(c.Profiles[source].CodexHome, s.MCP, s.Skills, s.Published)
			if e != nil {
				return e
			}
			kind := "catalog"
			if !s.MCP {
				kind = "skills"
			} else if !s.Skills {
				kind = "mcp"
			}
			view := cat.RecipientView(plan)
			target := func(pr config.Profile) *sharedmcp.Catalog {
				if pr.External {
					return view
				}
				return cat
			}
			profiles := object{}
			unavailable := []string{}
			external := []string{}
			pending := []string{}
			ready := []string{}
			for _, n := range config.SortedProfileNames(c) {
				pr := c.Profiles[n]
				if n == source || !pr.External && s.Excluded[pr.ID] {
					continue
				}
				if pr.External && (!s.Recipients[pr.ID] || pr.Identity == "") {
					external = append(external, n)
					continue
				}
				d, _ := project(target(pr), pr, n, kind, false)
				if pr.External {
					d["recipient"] = true
				}
				profiles[n] = d
				skills, _ := d["skills"].(sharedmcp.SkillPlan)
				if d["error"] != nil {
					unavailable = append(unavailable, n)
				}
				if d["conflict"] == true || len(skills.Remove) > 0 {
					// Local definitions always win. Do not let a local MCP block unrelated additions.
					if pr.External && d["error"] == nil && len(skills.Remove) == 0 && d["changed"] == true {
						ready = append(ready, n)
					}
					pending = append(pending, n)
					continue
				}
				if d["changed"] == true {
					ready = append(ready, n)
				}
			}
			out["added"], out["updated"], out["incompatible"], out["conflicts"], out["retained"] = plan.Added, plan.Updated, plan.Incompatible, plan.Conflicts, plan.Retained
			out["profiles"], out["external"], out["pending"], out["targets"] = profiles, external, pending, ready
			out["failed"] = unavailable
			out["revision"] = cat.Revision()
			// Re-registering a destination with the same name must invalidate the preview.
			ids := make(map[string]string, len(c.Profiles))
			for name, pr := range c.Profiles {
				ids[name] = pr.ID
			}
			proof, _ := json.Marshal([]any{source, s.SourceID, s.MCP, s.Skills, s.Auto, ids, fmt.Sprintf("%x", sha256.Sum256(before)), cat.Revision(), profiles, external, excluded, plan})
			review := fmt.Sprintf("%x", sha256.Sum256(proof))
			out["review"] = review
			if op == "preview" {
				return nil
			}
			if !auto && args[1] != review {
				return sharedmcp.ErrConflict
			}
			if a.preview {
				return nil
			}
			newSkills := false
			for _, key := range plan.Added {
				if strings.HasPrefix(key, "skills/") {
					newSkills = true
				}
			}
			// Changing a reviewed executable or skill on an external target needs a fresh review.
			if (len(plan.Conflicts) > 0 && !preferSource) || (auto && (newSkills || len(recipients) > 0 && (len(plan.Added)+len(plan.Updated) > 0))) {
				s.Status = "Review required"
				s.Approved = false
				out["status"], out["approved"] = s.Status, false
				return nil
			}
			changed := len(plan.Added)+len(plan.Updated)+len(plan.Conflicts) > 0
			if changed {
				if e := cat.Publish(root, before); e != nil {
					return e
				}
			}
			for _, n := range ready {
				d, bad := project(target(c.Profiles[n]), c.Profiles[n], n, kind, true)
				profiles[n] = d
				if d["error"] != nil {
					unavailable = append(unavailable, n)
				}
				if bad && !slices.Contains(pending, n) {
					pending = append(pending, n)
				}
			}
			if s.Published == nil {
				s.Published = map[string]string{}
			}
			for k, v := range plan.Digests {
				s.Published[k] = v
			}
			s.Approved = true
			s.Status = "In sync"
			if changed || len(ready) > 0 {
				s.Status = "Updated"
			}
			if len(plan.Incompatible) > 0 {
				s.Status = "Incompatible resources"
			}
			if len(pending) > 0 {
				s.Status = "Pending conflicts"
			}
			if len(unavailable) > 0 {
				s.Status = "Sync failed"
			} else {
				s.Last = time.Now().UTC().Format(time.RFC3339)
			}
			out["failed"] = unavailable
			out["status"], out["approved"], out["last_sync"], out["pending"], out["revision"] = s.Status, true, s.Last, pending, cat.Revision()
			return nil
		})
		if e != nil && !readOnly && e != sharedmcp.ErrConflict {
			failed = true
			s.Status = "Sync failed"
			return nil
		}
		return e
	})
	if err != nil || failed {
		a.reason = "sharing_unavailable"
		if err == sharedmcp.ErrConflict {
			a.reason = "review_required"
		}
		return 1
	}
	return 0
}
