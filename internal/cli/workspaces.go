package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/PReeSny/codxs/internal/config"
)

// Groups are explicit display labels. Every operation still addresses a registration.
func (a *App) workspace(args []string) int {
	if len(args) == 0 {
		return 2
	}
	op := args[0]
	arity := map[string]int{"list": 1, "select": 2, "label": 3, "group": 3, "start-dir": 3, "default": 2}
	if arity[op] != len(args) && !(op == "select" && len(args) == 3) {
		return 2
	}
	if op == "list" {
		c, err := config.LoadAvailable()
		if err != nil || a.expectedID != "" && c.Profiles[a.selected].ID != a.expectedID {
			return 1
		}
		rows := []object{}
		for _, n := range config.SortedProfileNames(c) {
			rows = append(rows, workspaceView(c, n))
		}
		return a.inventory(c, object{"workspaces": rows})
	}
	err := a.workspaceTransaction(a.preview || op == "select", func(c *config.Config) error {
		n := args[1]
		pr, ok := c.Profiles[n]
		if !ok || op == "select" && len(args) == 3 && args[2] != pr.ID {
			return errors.New("unknown workspace")
		}
		switch op {
		case "default":
			if err := setDefaultWorkspace(c, n); err != nil {
				return err
			}
		case "label", "group", "start-dir":
			v := args[2]
			if v == "" || strings.IndexFunc(v, unicode.IsControl) >= 0 {
				return errors.New("invalid value")
			}
			if v == "--clear" {
				v = ""
			}
			if op == "label" {
				if len(v) > 96 || strings.Contains(v, "@") {
					return errors.New("invalid label")
				}
				pr.DisplayName = v
			} else if op == "group" {
				if len(v) > 96 || strings.TrimSpace(v) != v || strings.Contains(v, "@") {
					return errors.New("invalid group")
				}
				pr.Group = v
			} else {
				if v != "" {
					dir, e := config.NormalizePath(v)
					if e != nil {
						return e
					}
					info, e := os.Stat(dir)
					if e != nil || !info.IsDir() {
						return errors.New("invalid directory")
					}
					v = dir
				}
				pr.StartDir = v
			}
			c.Profiles[n] = pr
		}
		a.result = workspaceView(c, n)
		return nil
	})
	if err != nil {
		return 1
	}
	return 0
}

func workspaceView(c *config.Config, n string) object {
	pr := c.Profiles[n]
	return object{"name": n, "id": pr.ID, "display_name": pr.DisplayName, "group": pr.Group, "start_dir": pr.StartDir, "default": c.DefaultProfile == n}
}

func setDefaultWorkspace(c *config.Config, name string) error {
	if _, ok := c.Profiles[name]; !ok {
		return fmt.Errorf("profile %q does not exist", name)
	}
	c.DefaultProfile = name
	return nil
}
