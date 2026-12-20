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
	arity := map[string]int{"enabled": 2, "recipient": 3, "status": 1, "source": 2, "mcp": 2, "skills": 2, "instructions": 2, "auto": 2, "preview": 1, "sync": 2}
	preferSource := op == "sync" && len(args) == 3 && args[2] == "--prefer-source" && args[1] != "auto"
	resolution := ""
	if op == "sync" && len(args) == 4 && args[1] != "auto" {
		resolution = map[string]string{"--adopt-instructions": "adopt", "--prepend-instructions": "prepend", "--keep-instructions": "keep", "--restore-instructions": "restore", "--remove-instructions": "remove", "--rollback-instructions": "rollback"}[args[2]]
	}
	if len(args) != arity[op] && !preferSource && resolution == "" {
		return 2
	}
	if op == "recipient" && args[2] != "on" && args[2] != "off" {
		return 2
	}
	if (op == "enabled" || op == "mcp" || op == "skills" || op == "instructions" || op == "auto") && args[1] != "on" && args[1] != "off" {
		return 2
	}
	readOnly := op == "status" || op == "preview" || a.preview
	failed := false
	err := config.SharingTransaction(readOnly, func(c *config.Config, offline map[string]config.Profile) error {
		if a.expectedID != "" && c.Profiles[a.selected].ID != a.expectedID {
			return sharedmcp.ErrConflict
		}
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
		case "mcp", "skills", "instructions":
			flag := &s.MCP
			if op == "skills" {
				flag = &s.Skills
			} else if op == "instructions" {
				flag = &s.Instructions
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
		out := object{"enabled": !s.Disabled, "recipients": recipients, "excluded": excluded, "source": source, "source_id": s.SourceID, "mcp": s.MCP, "skills": s.Skills, "instructions": s.Instructions, "auto": s.Auto, "approved": s.Approved, "status": s.Status, "last_sync": s.Last}
		a.result = out
		if op != "preview" && op != "sync" {
			return nil
		}
		if s.Disabled || source == "" || (!s.MCP && !s.Skills && !s.Instructions && !s.InstructionHistory) {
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
		e = sharedmcp.LockedSharing(root, s.MCP || s.Skills, func(cat *sharedmcp.Catalog) error {
			before, _ := json.Marshal(cat)
			var privateRoot string
			var instructions sharedmcp.InstructionSource
			inspect := s.Instructions || s.InstructionHistory && !auto
			if inspect {
				var err error
				privateRoot, err = config.ManagerConfigDir()
				if err != nil {
					return err
				}
				if s.Instructions {
					instructions = sharedmcp.ReadInstructions(c.Profiles[source])
				} else {
					instructions = sharedmcp.DisabledInstructions(c.Profiles[source])
				}
				out["instruction_source"] = instructions
			}
			proofs := map[string]string{}
			copies := map[string]sharedmcp.InstructionPlan{}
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
				d := object{"name": n, "id": pr.ID}
				if s.MCP || s.Skills {
					d, _ = project(target(pr), pr, n, kind, false)
				}
				if inspect {
					ip := instructions.Plan(privateRoot, pr, auto, "")
					copies[n] = ip
					proofs[n] = ip.Proof()
					d["instructions"] = ip
				}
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
			for n, pr := range offline {
				if pr.External && !s.Recipients[pr.ID] || !pr.External && s.Excluded[pr.ID] {
					continue
				}
				profiles[n] = object{"id": pr.ID, "instructions": sharedmcp.InstructionPlan{State: "Unavailable"}}
				pending = append(pending, n)
			}
			slices.Sort(pending)
			catalogPending := slices.Clone(pending)
			catalogReady := slices.Clone(ready)
			for _, n := range config.SortedProfileNames(c) {
				ip, ok := copies[n]
				if !ok {
					continue
				}
				if ip.Changed() && !slices.Contains(ready, n) {
					ready = append(ready, n)
				}
				if s.Instructions && !ip.Changed() && ip.State != "No changes" && !slices.Contains(pending, n) {
					pending = append(pending, n)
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
			proof, _ := json.Marshal([]any{source, s.SourceID, s.MCP, s.Skills, s.Instructions, instructions, proofs, s.Auto, ids, fmt.Sprintf("%x", sha256.Sum256(before)), cat.Revision(), profiles, external, excluded, plan})
			review := fmt.Sprintf("%x", sha256.Sum256(proof))
			out["review"] = review
			if op == "preview" {
				return nil
			}
			if !auto && args[1] != review {
				return sharedmcp.ErrConflict
			}
			if resolution != "" {
				n := args[3]
				ip, ok := copies[n]
				allowed := map[string]bool{"adopt": ip.Adopt, "prepend": ip.Prepend, "keep": ip.Keep, "restore": ip.Restore, "remove": ip.Remove, "rollback": ip.Undo}
				if !ok || !allowed[resolution] || !s.Instructions && (resolution == "restore" || resolution == "adopt" || resolution == "prepend") {
					return sharedmcp.ErrConflict
				}
				fix := instructions.Plan(privateRoot, c.Profiles[n], false, resolution)
				if !fix.SameInput(ip) || !fix.Changed() {
					return sharedmcp.ErrConflict
				}
				if a.preview {
					return nil
				}
				if e := fix.Apply(); e != nil {
					return sharedmcp.ErrConflict
				}
				s.InstructionHistory = true
				s.Status = "Review required"
				if resolution == "adopt" || resolution == "prepend" {
					remaining := slices.DeleteFunc(slices.Clone(pending), func(name string) bool { return name == n && !slices.Contains(catalogPending, n) })
					out["pending"] = remaining
					profiles[n].(object)["instructions"] = instructions.Plan(privateRoot, c.Profiles[n], false, "")
					if s.Approved && len(remaining) == 0 && len(ready) == 0 && len(unavailable) == 0 && len(plan.Conflicts)+len(plan.Added)+len(plan.Updated) == 0 {
						s.Status = "Updated"
						s.Last = time.Now().UTC().Format(time.RFC3339)
					}
				}
				if resolution == "keep" {
					s.Status = "Pending conflicts"
				}
				if resolution == "restore" && len(pending) == 1 && len(ready) == 0 && len(unavailable) == 0 {
					s.Status = "Updated"
					out["pending"] = []string{}
					s.Last = time.Now().UTC().Format(time.RFC3339)
				}
				out["status"], out["last_sync"] = s.Status, s.Last
				out["resolved"] = n
				return nil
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
			for _, n := range catalogReady {
				d, bad := project(target(c.Profiles[n]), c.Profiles[n], n, kind, true)
				profiles[n] = d
				if d["error"] != nil {
					unavailable = append(unavailable, n)
				}
				if bad && !slices.Contains(pending, n) {
					pending = append(pending, n)
				}
			}
			for _, n := range config.SortedProfileNames(c) {
				ip, ok := copies[n]
				if !ok {
					continue
				}
				if ip.Changed() {
					if ip.Apply() != nil {
						ip.State = "Conflict"
						if !slices.Contains(pending, n) {
							pending = append(pending, n)
						}
					} else {
						s.InstructionHistory = true
					}
				}
				profiles[n].(object)["instructions"] = ip
			}
			if s.Published == nil {
				s.Published = map[string]string{}
			}
			for k, v := range plan.Digests {
				s.Published[k] = v
			}
			// Approval covers the policy. A blocked recipient retains its own
			// digest and cannot silently accept a replacement on the next run.
			s.Approved = !s.Instructions || instructions.State == "Ready" || auto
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
			out["status"], out["approved"], out["last_sync"], out["pending"], out["revision"] = s.Status, s.Approved, s.Last, pending, cat.Revision()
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
