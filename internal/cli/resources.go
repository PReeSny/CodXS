package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
)

var resourceActions = []string{"list", "create", "add", "edit", "drop", "remove", "inspect", "get", "import", "sync", "diagnose", "preview", "rollback"}

func catalogNames() ([]string, error) {
	root, err := config.SharedCodexHome()
	if err != nil {
		return nil, err
	}
	c, err := sharedmcp.Load(root)
	if err != nil {
		return nil, err
	}
	return c.Names(), nil
}

func normalizeResource(kind string, args []string) []string {
	if len(args) == 0 {
		return nil
	}
	args = slices.Clone(args)
	switch args[0] {
	case "get":
		args[0] = "inspect"
	case "remove":
		args[0] = "drop"
	case "add":
		args[0] = "create"
		if kind != "skills" && len(args) >= 4 {
			var spec any
			switch args[2] {
			case "--":
				spec = args[3:]
			case "--url":
				d := object{"url": args[3]}
				if len(args) == 6 && args[4] == "--bearer-token-env-var" {
					d["bearer_token_env_var"] = args[5]
				} else if len(args) != 4 {
					return nil
				}
				spec = d
			default:
				return nil
			}
			raw, _ := json.Marshal(spec)
			args = []string{"create", args[1], string(raw)}
		}
	}
	if len(args) == 2 && args[0] == "sync" && args[1] == "--all" {
		return args[:1]
	}
	return args
}
func (a *App) resources(kind string, args []string) int {
	args = normalizeResource(kind, args)
	if len(args) == 0 {
		return 2
	}
	for _, s := range args {
		if s == "" {
			return 2
		}
	}
	op := args[0]
	switch op {
	case "list":
		if len(args) != 1 {
			return 2
		}
	case "inspect", "drop":
		if len(args) != 2 {
			return 2
		}
	case "preview", "sync", "diagnose", "rollback":
		if len(args) > 2 {
			return 2
		}
	case "create", "edit", "import":
		if len(args) != 3 {
			return 2
		}
	default:
		return 2
	}
	err := a.transaction(true, func(cfg *config.Config) error {
		root, e := config.SharedCodexHome()
		if e != nil {
			return e
		}
		return sharedmcp.Locked(root, func(c *sharedmcp.Catalog) error {
			if op == "list" {
				data := object{"revision": c.Revision(), "previous": c.Previous}
				if kind != "skills" {
					data["servers"] = c.Names()
				}
				if kind != "mcp" {
					data["skills"] = c.SkillNames()
				}
				a.result = data
				return nil
			}
			if op == "inspect" {
				data, err := c.Inspect(kind, args[1])
				a.result = data
				return err
			}
			var target, name string
			mutate := op != "preview" && op != "diagnose" && op != "sync"
			write := !a.preview && (mutate || op == "sync")
			before, err := json.Marshal(c)
			if err != nil {
				return err
			}
			if mutate {
				if op == "rollback" {
					rev := ""
					if len(args) > 1 {
						rev = args[1]
					}
					if err = c.Restore(root, rev, kind); err != nil {
						return err
					}
				} else {
					name = args[1]
					spec := ""
					if len(args) > 2 {
						spec = args[2]
					}
					if err = c.Mutate(kind, op, name, spec); err != nil {
						return err
					}
				}
			} else if len(args) == 2 {
				target = args[1]
				p, ok := cfg.Profiles[target]
				if !ok || p.External || cfg.Sharing != nil && cfg.Sharing.Excluded[p.ID] {
					return sharedmcp.ErrConflict
				}
			}

			after, _ := json.Marshal(c)
			changed := !bytes.Equal(before, after)
			if changed && write {
				if err = c.Publish(root, before); err != nil {
					return err
				}
			}
			pending := []string{}
			profiles := object{}
			external := []string{}
			for _, n := range config.SortedProfileNames(cfg) {
				if target != "" && target != n {
					continue
				}
				p := cfg.Profiles[n]
				if cfg.Sharing != nil && cfg.Sharing.Excluded[p.ID] {
					continue
				}
				if p.External {
					external = append(external, n)
					continue
				}
				d, failed := project(c, p, n, kind, write)
				profiles[n] = d
				if failed {
					pending = append(pending, n)
				}
				if target != "" {
					if d["error"] != nil {
						return sharedmcp.ErrStorage
					}
					a.result = d
					return nil
				}
			}
			a.result = object{"servers": c.Names(), "skills": c.SkillNames(), "action": op, "server": name, "resource": name, "changed": changed, "revision": c.Revision(), "previous": c.Previous, "profiles": profiles, "pending": pending, "external": external}

			return nil
		})
	})
	if err == nil {
		return 0
	}
	a.reason = "catalog_unavailable"
	switch {
	case errors.Is(err, sharedmcp.ErrPlatform):
		a.reason = "unsupported_platform"
	case errors.Is(err, sharedmcp.ErrUnsafe):
		a.reason = "unsafe_resource"
	case errors.Is(err, sharedmcp.ErrFormat):
		a.reason = "unsupported_format"
	case errors.Is(err, sharedmcp.ErrConflict):
		a.reason = "resource_conflict"
	case errors.Is(err, sharedmcp.ErrMissing):
		a.reason = "resource_missing"
	}
	return 1
}

func project(c *sharedmcp.Catalog, p config.Profile, n, kind string, write bool) (object, bool) {
	d := object{"name": n, "id": p.ID}
	changed, conflict := false, false
	if kind != "skills" {
		r, err := c.SyncMCP(p.CodexHome, p.ExcludedMCPServers, write)
		if err != nil {
			d["error"] = "mcp_unavailable"
			conflict = true
		}
		d["inherited"], d["local_overrides"], d["excluded"] = r.Inherited, r.LocalOverrides, r.Excluded
		changed = r.Changed
		conflict = conflict || len(r.LocalOverrides) > 0 || len(r.Excluded) > 0
	}
	if kind != "mcp" {
		plan, e := c.SyncSkills(p.CodexHome, write)
		if e != nil {
			d["error"] = "skills_unavailable"
			conflict = true
		}
		d["skills"] = plan
		changed = changed || plan.Changed()
		conflict = conflict || len(plan.Conflicts) > 0
	}
	d["changed"] = changed
	d["conflict"] = conflict
	return d, conflict || (!write && changed)
}
