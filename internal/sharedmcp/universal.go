package sharedmcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

var ErrUnsafe = errors.New("unsafe resource or credential literal")
var ErrPlatform = errors.New("incompatible native command")
var ErrFormat = errors.New("unsupported resource format")
var ErrConflict = errors.New("resource conflict")
var ErrMissing = errors.New("resource not found")
var ErrStorage = errors.New("catalog inaccessible or corrupt")
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Catalog struct {
	absent    bool
	recipient bool
	Version   int               `json:"version"`
	Previous  string            `json:"previous,omitempty"`
	Servers   map[string]any    `json:"mcpServers"`
	Skills    map[string]Bundle `json:"skills"`
}

func hash(b []byte) string         { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (c Catalog) Revision() string { b, _ := json.Marshal(c); return hash(b) }

func regular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return nil, ErrStorage
	}
	return os.ReadFile(path)
}

func decodeCatalog(b []byte) (Catalog, error) {
	var c Catalog
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if !json.Valid(b) || d.Decode(&c) != nil {
		return c, ErrFormat
	}
	return c, c.validate()
}
func (c Catalog) validate() error {
	if c.Version != 1 || c.Servers == nil || c.Skills == nil || c.Previous != "" && !digestPattern.MatchString(c.Previous) {
		return ErrFormat
	}
	for _, names := range [][]string{sortedKeys(c.Servers), c.SkillNames()} {
		seen := map[string]bool{}
		for _, name := range names {
			if !safeName(name) || seen[strings.ToLower(name)] {
				return ErrUnsafe
			}
			seen[strings.ToLower(name)] = true
		}
	}
	for _, raw := range c.Servers {
		if err := checkServer(raw); err != nil {
			return err
		}
	}
	for name, b := range c.Skills {
		if err := b.validate(name); err != nil {
			return err
		}
	}
	return nil
}

// The legacy TOML is a read-only seed. After first commit only catalog.json
// defines desired state. No authentication files enter a revision.
func Load(root string) (Catalog, error) {
	b, err := regular(filepath.Join(root, "catalog.json"))
	if err == nil {
		return decodeCatalog(b)
	}
	if !os.IsNotExist(err) {
		return Catalog{}, ErrStorage
	}
	c := Catalog{Version: 1, Servers: map[string]any{}, Skills: map[string]Bundle{}}
	b, err = regular(filepath.Join(root, "config.toml"))
	if os.IsNotExist(err) {
		c.absent = true
		return c, nil
	}
	if err != nil {
		return c, ErrStorage
	}
	doc, e := parseDocument(b, "legacy")
	if e != nil {
		return c, ErrFormat
	}
	if v, ok := doc["mcp_servers"]; ok {
		servers, ok := v.(map[string]any)
		if !ok {
			return c, ErrFormat
		}
		c.Servers = servers
	}
	return c, c.validate()
}

func directory(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return os.MkdirAll(path, 0700)
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrStorage
	}
	return nil
}

// Serialize publication and reconciliation across independent registries.
func Locked(root string, fn func(*Catalog) error) error {
	return LockedSharing(root, true, fn)
}

// Keep one lock for the whole review. Instructions alone do not need
// to parse, migrate or repair an unrelated MCP and skill catalog.
func LockedSharing(root string, useCatalog bool, fn func(*Catalog) error) error {
	if err := directory(root); err != nil {
		return ErrStorage
	}
	lock := flock.New(filepath.Join(root, "catalog.lock"))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 25*time.Millisecond)
	if err != nil || !ok {
		return ErrStorage
	}
	defer lock.Unlock()
	if !useCatalog {
		return fn(&Catalog{Version: 1, Servers: map[string]any{}, Skills: map[string]Bundle{}})
	}
	c, err := Load(root)
	if err != nil {
		return err
	}
	return fn(&c)
}

func (c *Catalog) Publish(root string, before []byte) error {
	if err := c.validate(); err != nil {
		return err
	}
	dir := filepath.Join(root, "revisions")
	if err := directory(dir); err != nil {
		return ErrStorage
	}
	c.Previous = hash(before)
	after, err := json.Marshal(c)
	if err != nil || len(after) > 32<<20 || len(before) > 32<<20 {
		return ErrFormat
	}
	if err = atomicWrite(filepath.Join(dir, c.Previous+".json"), before, 0600); err != nil {
		return ErrStorage
	}
	if err = atomicWrite(filepath.Join(root, "catalog.json"), after, 0600); err != nil {
		return ErrStorage
	}
	return nil
}
func (c *Catalog) Restore(root, revision, kind string) error {
	automatic := revision == ""
	if automatic {
		revision = c.Previous
	}
	seen := map[string]bool{}
	for digestPattern.MatchString(revision) && !seen[revision] {
		seen[revision] = true
		b, e := regular(filepath.Join(root, "revisions", revision+".json"))
		if e != nil || hash(b) != revision {
			return ErrStorage
		}
		old, e := decodeCatalog(b)
		if e != nil {
			return e
		}
		next := *c
		if kind != "skills" {
			next.Servers = old.Servers
		}
		if kind != "mcp" {
			next.Skills = old.Skills
		}
		if !automatic || next.Revision() != c.Revision() {
			*c = next
			return nil
		}
		revision = old.Previous
	}
	return ErrMissing
}
func (c Catalog) Names() []string { return sortedKeys(c.Servers) }
func (c Catalog) SkillNames() []string {
	names := []string{}
	for k := range c.Skills {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}
func (c Catalog) Inspect(kind, name string) (map[string]any, error) {
	if kind == "skills" {
		b, ok := c.Skills[name]
		if !ok {
			return nil, ErrMissing
		}
		return map[string]any{"name": name, "files": len(b), "format": "SKILL.md"}, nil
	}
	raw, ok := c.Servers[name]
	if !ok {
		return nil, ErrMissing
	}
	d := raw.(map[string]any)
	transport := "stdio"
	if d["url"] != nil {
		transport = "http"
	}
	return map[string]any{"name": name, "transport": transport, "fields": sortedKeys(d)}, nil
}
func (c *Catalog) Mutate(kind, action, name, spec string) error {
	c.absent = false
	if !safeName(name) {
		return ErrUnsafe
	}
	if kind == "skills" {
		_, exists := c.Skills[name]
		if exists != (action == "edit" || action == "drop") {
			return ErrConflict
		}
		if action == "drop" {
			delete(c.Skills, name)
			return nil
		}
		b, err := readBundle(spec, false)
		if err != nil {
			return err
		}
		c.Skills[name] = b
	} else if action == "import" {
		if _, ok := c.Servers[name]; ok {
			return ErrConflict
		}
		server, err := importServer(spec, name)
		if err != nil {
			return err
		}
		c.Servers[name] = server
	} else {
		if action != "drop" {
			if !strings.HasPrefix(strings.TrimSpace(spec), "{") && sensitive(spec) {
				return ErrUnsafe
			}
			if _, err := endpoint(spec); err != nil {
				if errors.Is(err, ErrPlatform) || errors.Is(err, ErrUnsafe) {
					return err
				}
				return ErrFormat
			}
		}
		if err := mutateServer(c.Servers, action, name, spec); err != nil {
			return ErrConflict
		}
	}
	return c.validate()
}
func (c Catalog) SyncMCP(home string, excluded []string, write bool) (Result, error) {
	path := filepath.Join(home, "config.toml")
	if data, err := regular(path); err != nil || (c.absent && bytes.Contains(data, []byte(beginMarker))) {
		return Result{}, ErrStorage
	}
	return syncServers(c.Servers, path, excluded, write, c.recipient)
}
