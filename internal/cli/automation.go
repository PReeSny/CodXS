package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
)

type object = map[string]any

func view(name string, p config.Profile) object {
	return object{"name": name, "id": p.ID, "home": p.CodexHome, "external": p.External, "model": p.Model, "effort": p.Effort, "yolo": p.YOLO, "permissions": p.Mode()}
}
func inactive(name string) error {
	dir, err := config.ManagerConfigDir()
	if err != nil {
		return err
	}
	m := appserver.Manager{Home: dir}
	health := m.Status(context.Background(), name)
	if health.Error != "" && health.PID == 0 {
		return errors.New("cannot verify daemon state")
	}
	if health.Running {
		return errors.New("stop daemon before changing registration")
	}
	return nil
}

func (a *App) automation(args []string) int {
	dry := false
	for len(args) > 0 && (args[0] == "--json" || args[0] == "--dry-run") {
		dry = dry || args[0] == "--dry-run"
		args = args[1:]
	}
	op := ""
	if len(args) > 0 {
		op, args = args[0], args[1:]
	}
	worker := App{Out: io.Discard, Err: io.Discard, Version: a.Version, preview: dry}
	code := worker.perform(op, args)
	response := object{"version": 1, "ok": code == 0, "code": code, "dry_run": dry}
	if code == 0 {
		response["data"] = worker.result
		if d, ok := worker.result.(object); ok {
			partial, _ := d["partial"].(bool)
			for _, key := range []string{"pending", "failed", "conflicts", "incompatible"} {
				if names, ok := d[key].([]string); ok && len(names) > 0 {
					partial = true
				}
			}
			response["partial"] = partial || d["status"] == "Pending conflicts" || d["status"] == "Incompatible resources" || d["status"] == "Source unavailable" || d["conflict"] == true || d["status"] == "Review required" || d["status"] == "Sync failed"
		}
	} else {
		reason := "conflict_or_unavailable"
		if worker.reason != "" {
			reason = worker.reason
		}
		if code == 2 && worker.reason == "" {
			reason = "usage"
		}
		response["error"] = reason
		hint := map[string]string{
			"invalid_effort":          "Choose an effort advertised by codxs models NAME.",
			"invalid_model":           "Use a model ID from codxs models NAME.",
			"invalid_permissions":     "Choose standard, inherited, yolo --confirm or custom read-only|workspace-write on-request|never.",
			"usage":                   "Check codxs --help and argument order.",
			"unknown_profile":         "Use codxs list to select a registered name.",
			"confirmation_required":   "Unrestricted access disables sandbox and approvals. Confirm with --confirm.",
			"review_required":         "Run codxs sharing preview and review the current plan.",
			"sharing_unavailable":     "Check source, content and destinations with codxs sharing status.",
			"query_unavailable":       "No data available. Check the selected workspace and retry.",
			"daemon_required":         "Run codxs daemon start NAME first.",
			"conflict_or_unavailable": "Check codxs doctor and codxs list.",
		}
		if msg := codex.Problem(reason).Error(); msg != "" {
			hint[reason] = msg
		}
		if hint[reason] == "" {
			hint[reason] = "Check codxs --help and the selected registration."
		}
		if hint[reason] != "" {
			response["hint"] = hint[reason]
		}
		fmt.Fprintln(a.Err, reason)
	}
	if json.NewEncoder(a.Out).Encode(response) != nil {
		return 1
	}
	return code
}

func (a *App) perform(op string, args []string) int {
	if len(args) > 0 && args[0] == "--id" {
		switch op {
		case "account", "limits", "models", "identity", "effective", "instances", "show", "usage", "mcps":
			if len(args) < 2 {
				return 2
			}
			cfg, err := config.LoadAvailable()
			if err != nil {
				return 1
			}
			name, err := cfg.NameByID(args[1])
			if err != nil {
				a.reason = "unknown_profile"
				return 1
			}
			a.selected, a.expectedID = name, args[1]
			args = append([]string{name}, args[2:]...)
		}
	}
	switch op {
	case "capabilities":
		if len(args) != 0 {
			return 2
		}
		a.result = object{
			"authorization":       object{"yolo": "permissions NAME yolo --confirm", "legacy_yolo": "yolo NAME on --confirm"},
			"aliases":             object{"workspace default": "default", "permissions [NAME]": "effective [NAME]", "resource": object{"add": "create", "get": "inspect", "remove": "drop", "diagnose": "preview"}},
			"text_aliases":        object{"ls": "list", "rm": "remove", "use": "run", "-h": "help", "--help": "help", "-v": "version", "--version": "version"},
			"settings_keys":       []string{"theme", "background", "spacing", "selection", "alignment", "bars", "colors", "email", "paths", "startup", "expand", "session", "refresh", "time", "mouse", "keys"},
			"collective":          []string{"limits --all", "identity --all"},
			"permissions":         []string{"inherited", "standard", "yolo --confirm", "custom SANDBOX APPROVAL"},
			"launch":              "open [NAME] -- [ARGS]",
			"launch_by_id":        "open --id ID [ARGS...]",
			"run_by_id":           "run --id ID -- [ARGS...]",
			"query_by_id":         []string{"show", "identity", "account", "models", "limits", "effective", "instances", "usage", "mcps"},
			"sharing_sync":        []string{"REVIEW", "REVIEW --prefer-source", "auto", "REVIEW --adopt-instructions NAME", "REVIEW --prepend-instructions NAME", "REVIEW --keep-instructions NAME", "REVIEW --restore-instructions NAME", "REVIEW --remove-instructions NAME", "REVIEW --rollback-instructions NAME"},
			"workspace_selection": "NAME [ID]",
			"email_modes":         []string{"full", "masked", "hidden"},
			"commands":            []string{"identity", "permissions", "effective", "workspace", "sharing", "capabilities", "settings", "catalog", "skills", "list", "show", "doctor", "current", "default", "add", "import", "rollback", "rename", "model", "effort", "yolo", "models", "limits", "account", "usage", "mcps", "instances", "daemon", "bindings", "mcp", "remove", "bind", "unbind"},
			"subcommands":         object{"settings": []string{"themes", "reset"}, "workspace": []string{"list", "select", "label", "group", "start-dir", "default"}, "sharing": []string{"enabled", "recipient", "status", "source", "mcp", "skills", "instructions", "auto", "preview", "sync"}, "catalog": resourceActions, "skills": resourceActions, "daemon": []string{"start", "status", "stop"}, "mcp": resourceActions},
			"compatibility":       object{"mcp": []string{"include", "exclude"}},
			"flags":               []string{"--json", "--dry-run"}, "version": a.Version,
		}
		return 0
	case "permissions":
		return a.permissions(args)
	case "identity":
		return a.collect(op, args)
	case "effective":
		return a.effective(args)
	case "workspace":
		return a.workspace(args)
	case "sharing":
		return a.sharing(args)
	case "settings":
		if len(args) == 1 && args[0] == "themes" {
			a.result = object{"themes": config.Themes()}
			return 0
		}
		var s config.UISettings
		var err error
		switch {
		case len(args) == 0:
			s, err = config.LoadUI()
		case len(args) == 1 && args[0] == "reset":
			s, err = config.UpdateUI("reset", "", a.preview)
		case len(args) == 2 && args[0] != "reset":
			s, err = config.UpdateUI(args[0], args[1], a.preview)
		default:
			return 2
		}
		if err != nil {
			return 1
		}
		a.result = s
		return 0
	case "catalog", "skills":
		return a.resources(op, args)
	case "limits":
		if len(args) == 1 && args[0] == "--all" {
			return a.collect(op, args)
		}
		return a.administer(op, args)
	case "models", "account", "usage", "mcps", "instances", "daemon":
		return a.administer(op, args)
	case "mcp":
		if len(args) == 0 {
			return 2
		}
		if args[0] == "include" || args[0] == "exclude" {
			return a.cmdMCPInclusion(args[0], args[1:])
		}
		return a.resources(op, args)
	case "bindings":
		if len(args) != 0 {
			return 2
		}
		cfg, err := config.LoadAvailable()
		if err != nil {
			return 1
		}
		a.result = object{"bindings": cfg.Bindings}
		return 0
	case "model", "effort", "yolo":
		return a.preference(op, args)
	case "rename":
		if len(args) != 2 {
			return 2
		}
		old, next := args[0], args[1]
		err := a.transaction(a.preview, func(c *config.Config) error {
			p, err := c.Rename(old, next)
			if err != nil {
				return err
			}
			if old != next {
				if err = inactive(old); err != nil {
					return err
				}
				if err = inactive(next); err != nil {
					return err
				}
			}
			data := view(next, p)
			data["previous_name"] = old
			data["changed"] = old != next
			a.result = data
			return nil
		})
		if err != nil {
			return 1
		}
		return 0
	case "add":
		return a.cmdAdd(args)
	case "remove":
		return a.cmdRemove(args)
	case "bind":
		return a.cmdBind(args)
	case "unbind":
		return a.cmdUnbind(args)
	case "default":
		if len(args) > 0 {
			a.result = object{"default": args[0]}
			if args[0] == "--clear" {
				a.result = object{"default": ""}
			}
			return a.cmdDefault(args)
		}
	case "confirm-import":
		if !a.internalView || len(args) != 4 {
			return 2
		}
		err := a.transaction(false, func(c *config.Config) error {
			name := args[1]
			p, changed, err := config.Reference(c, name, args[0])
			if err != nil {
				return err
			}
			if !changed || p.Identity != args[2] {
				return errors.New("directory changed")
			}
			if err = inactive(name); err != nil {
				return err
			}
			if args[3] == "default" && c.DefaultProfile == "" {
				c.DefaultProfile = name
			}
			a.result = view(name, p)
			return nil
		})
		if err != nil {
			return 1
		}
		return 0
	case "import", "rollback":
		if (op == "import" && (len(args) != 3 || args[0] != "--home")) || (op == "rollback" && len(args) != 2) {
			return 2
		}
		err := a.transaction(a.preview, func(c *config.Config) error {
			if op == "import" {
				name := args[2]
				p, changed, err := config.Reference(c, name, args[1])
				if err != nil {
					return err
				}
				if err = inactive(name); err != nil {
					return err
				}
				data := view(name, p)
				data["changed"] = changed
				if changed && a.preview {
					data["id"] = nil
				}
				a.result = data
				return nil
			}
			name := args[0]
			p, ok := c.Profiles[name]
			if !ok || !p.External || p.ID == "" || p.ID != args[1] || c.DefaultProfile == name || len(p.ExcludedMCPServers) > 0 {
				return errors.New("import changed")
			}
			for _, v := range c.Bindings {
				if v == name {
					return errors.New("profile bound")
				}
			}
			if err := inactive(name); err != nil {
				return err
			}
			delete(c.Profiles, name)
			a.result = view(name, p)
			return nil
		})
		if err != nil {
			return 1
		}
		return 0
	case "list", "doctor", "show", "current":
	default:
		return 2
	}
	load := config.LoadAvailable
	if op == "doctor" {
		load = config.Load
	}
	c, err := load()
	if err != nil {
		return 1
	}
	if op == "show" {
		if len(args) != 1 {
			return 2
		}
		p, ok := c.Profiles[args[0]]
		if !ok || a.expectedID != "" && p.ID != a.expectedID {
			a.reason = "unknown_profile"
			return 1
		}
		a.result = view(args[0], p)
		return 0
	}
	if op == "current" {
		if len(args) > 1 {
			return 2
		}
		path, err := os.Getwd()
		if err != nil {
			return 1
		}
		if len(args) == 1 {
			path = args[0]
		}
		name, source, ok := config.ResolveProfile(c, path)
		if !ok {
			return 1
		}
		p, ok := c.Profiles[name]
		if !ok {
			return 1
		}
		a.result = view(name, p)
		a.result.(object)["source"] = source
		return 0
	}
	if len(args) > 0 {
		return 2
	}
	if op == "doctor" {
		_, err := codex.Find()
		a.result = object{"codex_found": err == nil, "profiles": len(c.Profiles), "directory_checks": true}
		return 0
	}
	if op == "default" {
		a.result = object{"default": c.DefaultProfile}
		return 0
	}
	profiles := []object{}
	for _, name := range config.SortedProfileNames(c) {
		profiles = append(profiles, view(name, c.Profiles[name]))
	}
	return a.inventory(c, object{"profiles": profiles, "default": c.DefaultProfile})
}

// A readable but empty registry is distinct from one with only offline homes.
func (a *App) inventory(c *config.Config, result object) int {
	if len(c.Unavailable) > 0 && len(c.Profiles) == 0 {
		a.reason = "query_unavailable"
		return 1
	}
	if len(c.Unavailable) > 0 {
		result["failed"] = c.Unavailable
	}
	a.result = result
	return 0
}
