package sharedmcp

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SourcePlan contains only names and digests. Never serialize source files in diagnostics.
type SourcePlan struct {
	Added, Updated, Conflicts, Incompatible, Retained []string
	Digests                                           map[string]string
}

func digestValue(v any) string { b, _ := json.Marshal(v); return hash(b) }

// CheckSourceMCP validates local input without projecting the catalog onto its source.
func CheckSourceMCP(home string) error {
	_, err := sourceServers(home)
	return err
}

func sourceServers(home string) (map[string]any, error) {
	b, e := regular(filepath.Join(home, "config.toml"))
	if e != nil && !os.IsNotExist(e) {
		return nil, ErrStorage
	}
	b, _, e = stripManagedBlock(b)
	if e != nil {
		return nil, ErrFormat
	}
	doc, e := parseDocument(b, "source")
	if e != nil {
		return nil, ErrFormat
	}
	servers := table(doc, "mcp_servers")
	if doc["mcp_servers"] != nil && servers == nil {
		return nil, ErrFormat
	}
	return servers, nil
}

// MergeSource overlays compatible, locally authored resources. Never import the
// managed block back into the catalog, or infer deletion from a missing source.
func (c *Catalog) MergeSource(home string, mcp, skills bool, previous map[string]string) (SourcePlan, error) {
	return c.PlanSource(home, mcp, skills, previous, false)
}

// Commands, credential references and multi-file skills need a fresh review.
func needsReview(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		return x["command"] != nil || x["bearer_token_env_var"] != nil || x["env_http_headers"] != nil
	case Bundle:
		return len(x) != 1 || x["SKILL.md"].Executable
	}
	return false
}

// Keep the last published version of a pending item available to managed
// recipients only while the catalog still matches its verified digest.
func (c Catalog) ManagedView(plan SourcePlan, previous map[string]string) *Catalog {
	digests := maps.Clone(plan.Digests)
	for _, key := range plan.Retained {
		digests[key] = previous[key]
	}
	plan.Digests = digests
	return c.RecipientView(plan)
}

func (c *Catalog) PlanSource(home string, mcp, skills bool, previous map[string]string, auto bool) (SourcePlan, error) {
	p := SourcePlan{Digests: map[string]string{}}
	accept := func(key string, old, v any) bool {
		sum := digestValue(v)
		unchanged := old != nil && digestValue(old) == sum
		untrusted := needsReview(v) && previous[key] != sum
		diverged := old == nil && previous[key] != "" || old != nil && previous[key] != digestValue(old)
		if auto && (untrusted || !unchanged && (needsReview(old) || diverged)) {
			p.Conflicts = append(p.Conflicts, key)
			return false
		}
		p.Digests[key] = sum
		switch {
		case old == nil && previous[key] != "":
			p.Conflicts = append(p.Conflicts, key)
		case old == nil:
			p.Added = append(p.Added, key)
		case digestValue(old) == sum:
			return false
		case previous[key] != digestValue(old):
			p.Conflicts = append(p.Conflicts, key)
		default:
			p.Updated = append(p.Updated, key)
		}
		c.absent = false
		return true
	}
	if mcp {
		servers, e := sourceServers(home)
		if e != nil {
			if !auto {
				return p, e
			}
			p.Incompatible = append(p.Incompatible, "mcp/[source unavailable]")
			servers = nil
		}
		for _, n := range sortedKeys(servers) {
			v := servers[n]
			if !safeName(n) {
				p.Incompatible = append(p.Incompatible, "mcp/[invalid name]")
				continue
			}
			key := "mcp/" + n
			if checkServer(v) != nil {
				p.Incompatible = append(p.Incompatible, key)
				continue
			}
			if accept(key, c.Servers[n], v) {
				c.Servers[n] = v
			}
		}
	}
	if skills {
		dir := filepath.Join(home, "skills")
		info, e := os.Lstat(dir)
		var entries []os.DirEntry
		if e == nil {
			if !info.IsDir() {
				e = ErrUnsafe
			} else {
				entries, e = os.ReadDir(dir)
			}
		}
		if e != nil && !os.IsNotExist(e) {
			if !auto {
				return p, ErrStorage
			}
			p.Incompatible = append(p.Incompatible, "skills/[source unavailable]")
			entries = nil
		}
		for _, entry := range entries {
			n := entry.Name()
			lower := strings.ToLower(n)
			if strings.HasPrefix(n, ".") {
				continue
			}
			if !safeName(n) {
				p.Incompatible = append(p.Incompatible, "skills/[invalid name]")
				continue
			}
			path := filepath.Join(dir, n)
			key := "skills/" + n
			if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || strings.Contains(lower, "orchestrat") || strings.Contains(lower, "agent-control") || lower == "agents" || lower == "skill-installer" || lower == "skill-creator" {
				p.Incompatible = append(p.Incompatible, key)
				continue
			}
			if _, e := os.Lstat(filepath.Join(path, owner)); !os.IsNotExist(e) {
				continue
			}
			b, e := readBundle(path, false)
			if e != nil || b.validate(n) != nil {
				p.Incompatible = append(p.Incompatible, key)
				continue
			}
			var old any
			if existing, ok := c.Skills[n]; ok {
				old = existing
			}
			if accept(key, old, b) {
				c.Skills[n] = b
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(previous)) {
		if p.Digests[k] == "" && (mcp && strings.HasPrefix(k, "mcp/") || skills && strings.HasPrefix(k, "skills/")) {
			p.Retained = append(p.Retained, k)
		}
	}
	return p, c.validate()
}

// RecipientView limits external projections to compatible definitions from this source.
func (c Catalog) RecipientView(plan SourcePlan) *Catalog {
	c.recipient = true
	c.Servers = maps.Clone(c.Servers)
	c.Skills = maps.Clone(c.Skills)
	maps.DeleteFunc(c.Servers, func(n string, v any) bool { return plan.Digests["mcp/"+n] != digestValue(v) })
	maps.DeleteFunc(c.Skills, func(n string, v Bundle) bool { return plan.Digests["skills/"+n] != digestValue(v) })
	return &c
}
