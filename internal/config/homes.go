package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/PReeSny/codxs/internal/pathutil"
)

// Native registries only. DrvFS and UNC do not share a reliable lock namespace.
func NativePath(path string) (string, error) {
	if path == "" {
		return "", errors.New("empty path")
	}
	abs, err := filepath.Abs(expandHome(path))
	if err != nil {
		return "", err
	}
	abs, err = pathutil.Optional(abs)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" && strings.HasPrefix(abs, "\\\\") {
		return "", errors.New("network or WSL home requires native registry")
	}
	if runtime.GOOS == "linux" {
		parts := strings.Split(filepath.ToSlash(abs), "/")
		if (len(parts) > 2 && parts[1] == "mnt" && len(parts[2]) == 1) || (len(path) > 1 && path[1] == ':') || strings.HasPrefix(path, "\\\\") {
			return "", errors.New("use Windows registry for Windows paths")
		}
	}
	return abs, nil
}

func validateHomes(c *Config, unavailable map[string]Profile) error {
	ids := map[string]bool{}
	dirs := map[string]bool{}
	names := map[string]bool{}
	for name, p := range c.Profiles {
		if err := CheckCatalogHome(p.CodexHome); err != nil {
			return err
		}
		key := strings.ToLower(name)
		if names[key] {
			return errors.New("ambiguous profile names")
		}
		names[key] = true
		if p.ID != "" && ids[p.ID] {
			return errors.New("duplicate profile id")
		}
		ids[p.ID] = true
		if p.Identity == "" {
			continue
		}
		id, err := DirectoryID(p.CodexHome)
		if err != nil || id != p.Identity {
			if _, known := unavailable[name]; known || unavailable != nil && c.Sharing != nil && c.Sharing.Instructions {
				unavailable[name] = p
				continue
			}
			return fmt.Errorf("profile %s directory changed or unavailable", name)
		}
		if dirs[id] {
			return errors.New("duplicate directory identity")
		}
		dirs[id] = true
	}
	return nil
}

// Prevent catalog projections or locks inside registered homes and vice versa.
func CheckCatalogHome(home string) error {
	root, err := SharedCodexHome()
	if err != nil {
		return err
	}
	root, err = NativePath(root)
	if err != nil {
		return err
	}
	home, err = NativePath(home)
	if err != nil {
		return err
	}
	for _, pair := range [][2]string{{root, home}, {home, root}} {
		if rel, e := filepath.Rel(pair[0], pair[1]); e == nil && (rel == "." || filepath.IsLocal(rel)) {
			return errors.New("catalog overlaps profile home")
		}
	}
	return nil
}
func CheckUnique(c *Config, skip, home string) error {
	if err := CheckCatalogHome(home); err != nil {
		return err
	}
	info, err := os.Stat(home)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for n, p := range c.Profiles {
		if n == skip {
			continue
		}
		other, e := os.Stat(p.CodexHome)
		if home == p.CodexHome || (runtime.GOOS == "windows" && strings.EqualFold(home, p.CodexHome)) || (err == nil && e == nil && os.SameFile(info, other)) {
			return fmt.Errorf("directory already registered as %s", n)
		}
	}
	return nil
}

func Reference(c *Config, name, path string) (Profile, bool, error) {
	var empty Profile
	if err := ValidateProfileName(name); err != nil {
		return empty, false, err
	}
	home, err := NativePath(path)
	if err != nil {
		return empty, false, err
	}
	id, err := DirectoryID(home)
	if err != nil {
		return empty, false, err
	}
	for n := range c.Profiles {
		if n != name && strings.EqualFold(n, name) {
			return empty, false, errors.New("ambiguous name")
		}
	}
	if p, ok := c.Profiles[name]; ok {
		if p.External && p.Identity == id {
			return p, false, nil
		}
		return empty, false, errors.New("name already registered")
	}
	if err := CheckUnique(c, "", home); err != nil {
		return empty, false, err
	}
	p := NewProfile(home, "")
	p.External = true
	p.Identity = id
	c.Profiles[name] = p
	return p, true, nil
}
