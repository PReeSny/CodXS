package sharedmcp

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const owner = ".hub-skill-v1"

type Asset struct {
	Text       string `json:"text"`
	Executable bool   `json:"executable,omitempty"`
}
type Bundle map[string]Asset
type SkillPlan struct {
	Install   []string `json:"install"`
	Update    []string `json:"update"`
	Remove    []string `json:"remove"`
	Conflicts []string `json:"conflicts"`
}

func (p SkillPlan) Changed() bool { return len(p.Install)+len(p.Update)+len(p.Remove) > 0 }

func validFile(path string) bool {
	if !fs.ValidPath(path) || path == "." || !filepath.IsLocal(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if !safeName(part) || strings.ContainsAny(part, `\:`) {
			return false
		}
		switch strings.ToLower(part) {
		case "auth.json", "credentials.json", "config.toml", "id_rsa", "id_ed25519":
			return false
		}
	}
	return true
}
func (b Bundle) validate(name string) error {
	if len(b) == 0 || len(b) > 512 {
		return ErrFormat
	}
	total := 0
	seen := map[string]bool{}
	for path, v := range b {
		total += len(v.Text)
		if total > 4<<20 || !validFile(path) || seen[strings.ToLower(path)] {
			return ErrFormat
		}
		seen[strings.ToLower(path)] = true
		if sensitive(v.Text) {
			return ErrUnsafe
		}
	}
	doc := strings.ReplaceAll(b["SKILL.md"].Text, "\r\n", "\n")
	if !strings.HasPrefix(doc, "---\n") {
		return ErrFormat
	}
	meta, _, ok := strings.Cut(doc[4:], "\n---")
	if !ok {
		return ErrFormat
	}
	var id, desc string
	for _, line := range strings.Split(meta, "\n") {
		k, v, _ := strings.Cut(line, ":")
		switch k {
		case "name":
			id = strings.Trim(strings.TrimSpace(v), `"'`)
		case "description":
			desc = strings.TrimSpace(v)
		}
	}
	if id != name || desc == "" {
		return ErrFormat
	}
	return nil
}
func readBundle(dir string, installed bool) (Bundle, error) {
	if filepath.Base(dir) == "SKILL.md" && !installed {
		dir = filepath.Dir(dir)
	}
	dir = filepath.Clean(dir)
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrFormat
	}
	b := Bundle{}
	total := int64(0)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return ErrStorage
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return ErrStorage
		}
		rel = filepath.ToSlash(rel)
		if installed && rel == owner {
			return nil
		}
		if !validFile(rel) || d.Type()&os.ModeSymlink != 0 {
			return ErrUnsafe
		}
		if d.IsDir() {
			return nil
		}
		st, e := d.Info()
		if e != nil || !st.Mode().IsRegular() {
			return ErrUnsafe
		}
		total += st.Size()
		if total > 4<<20 || len(b) >= 512 {
			return ErrFormat
		}
		content, e := regular(path)
		if e != nil {
			return ErrStorage
		}
		b[rel] = Asset{Text: string(content), Executable: runtime.GOOS != "windows" && st.Mode()&0111 != 0}
		return nil
	})
	return b, err
}
func (b Bundle) digest(name string) string {
	values := b
	if runtime.GOOS == "windows" {
		values = Bundle{}
		for k, v := range b {
			values[k] = Asset{Text: v.Text}
		}
	}
	raw, _ := json.Marshal(values)
	return hash(append([]byte(name+"\n"), raw...))
}

// Only replace directories whose complete contents still match our marker.
func owned(dir, name string) (string, bool) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	marker, err := regular(filepath.Join(dir, owner))
	if err != nil {
		return "", false
	}
	b, err := readBundle(dir, true)
	if err != nil || b.validate(name) != nil {
		return "", false
	}
	sum := b.digest(name)
	return sum, string(marker) == sum
}
func (c Catalog) SyncSkills(home string, write bool) (SkillPlan, error) {
	p := SkillPlan{Install: []string{}, Update: []string{}, Remove: []string{}, Conflicts: []string{}}
	dir := filepath.Join(home, "skills")
	info, err := os.Lstat(dir)
	if err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return p, ErrUnsafe
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return p, ErrStorage
	}
	names := map[string]string{}
	for _, entry := range entries {
		n := entry.Name()
		names[strings.ToLower(n)] = n
		if _, exists := c.Skills[n]; exists || !safeName(n) || !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(dir, n)
		if _, e := os.Lstat(filepath.Join(path, owner)); os.IsNotExist(e) {
			continue
		}
		if _, ok := owned(path, n); ok && !c.absent {
			if !c.recipient {
				p.Remove = append(p.Remove, n)
			}
		} else {
			p.Conflicts = append(p.Conflicts, n)
		}
	}
	for _, name := range c.SkillNames() {
		n := names[strings.ToLower(name)]
		if n == "" {
			p.Install = append(p.Install, name)
			continue
		}
		sum, ok := owned(filepath.Join(dir, n), name)
		if n != name || !ok {
			p.Conflicts = append(p.Conflicts, name)
			continue
		}
		if sum != c.Skills[name].digest(name) {
			p.Update = append(p.Update, name)
		}
	}
	if !write || !p.Changed() {
		return p, nil
	}
	if err := directory(dir); err != nil {
		return p, ErrStorage
	}
	for _, name := range slices.Concat(p.Install, p.Update, p.Remove) {
		if err := deploy(dir, name, c.Skills[name], !slices.Contains(p.Install, name)); err != nil {
			return p, err
		}
	}
	return p, nil
}

func deploy(dir, name string, b Bundle, replace bool) error {
	target := filepath.Join(dir, name)
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".codxs-stage-")
	if err != nil {
		return ErrStorage
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(stage)
		}
	}()
	next := filepath.Join(stage, "next")
	if b != nil {
		for path, v := range b {
			mode := os.FileMode(0600)
			if v.Executable {
				mode = 0700
			}
			if err = atomicWrite(filepath.Join(next, filepath.FromSlash(path)), []byte(v.Text), mode); err != nil {
				return ErrStorage
			}
		}
		if err = atomicWrite(filepath.Join(next, owner), []byte(b.digest(name)), 0600); err != nil {
			return ErrStorage
		}
		if _, ok := owned(next, name); !ok {
			return ErrStorage
		}
	}
	old := filepath.Join(stage, "previous")
	if replace {
		if _, ok := owned(target, name); !ok {
			return ErrConflict
		}
		if err = os.Rename(target, old); err != nil {
			return ErrStorage
		}
		if _, ok := owned(old, name); !ok {
			if os.Rename(old, target) != nil {
				cleanup = false
			}
			return ErrConflict
		}
	}
	if b != nil {
		if err = os.Rename(next, target); err != nil {
			if replace && os.Rename(old, target) != nil {
				// Keep the verified old tree outside discovery if restoration fails.
				cleanup = false
			}
			return ErrStorage
		}
	}
	return nil
}
