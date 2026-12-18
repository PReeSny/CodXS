package cli

import (
	"errors"
	"strings"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/tui"
)

func (a *App) preference(op string, args []string) int {
	// Keep the v1 preference response while authorizing through the canonical command.
	if op == "yolo" && len(args) > 1 {
		mode := map[string]string{"on": "yolo", "off": "standard", "--clear": "inherited"}[args[1]]
		if mode == "" {
			return 2
		}
		return a.setPermissions(append([]string{args[0], mode}, args[2:]...), true)
	}
	if len(args) < 1 || len(args) > 2 || (len(args) == 2 && args[1] == "") {
		return 2
	}
	name := args[0]
	code := 1
	err := a.transaction(a.preview || len(args) == 1, func(c *config.Config) error {
		p, ok := c.Profiles[name]
		if !ok {
			a.reason = "unknown_profile"
			return errors.New("unknown profile")
		}
		next := p.Preferences
		if len(args) == 2 {
			value := args[1]
			if value == "--clear" {
				value = ""
			}
			switch op {
			case "model":
				next.Model = value
			case "effort":
				next.Effort = value
			}
			if err := c.SetPreferences(name, next); err != nil {
				a.reason = "invalid_" + op
				code = 2
				return err
			}
		}
		a.result = object{"name": name, "id": p.ID, "model": next.Model, "effort": next.Effort, "yolo": next.YOLO, "changed": next != p.Preferences}
		return nil
	})
	if err != nil {
		return code
	}
	return 0
}

// Apply defaults to each client invocation, including clients of an existing daemon.
func preferenceArgs(p config.Preferences, args []string) []string {
	if p == (config.Preferences{}) {
		return args
	}
	switch codexSubcommand(args) {
	case "", "exec", "review", "resume", "fork":
	default:
		return args
	}
	sandbox, approval := p.Policy()
	if p.YOLO {
		sandbox, approval = "", ""
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var override string
		switch {
		case arg == "--":
			i = len(args)
			continue
		case strings.HasPrefix(arg, "-s"), arg == "--sandbox", strings.HasPrefix(arg, "--sandbox="):
			sandbox = ""
			p.YOLO = false
		case strings.HasPrefix(arg, "-a"), arg == "--ask-for-approval", strings.HasPrefix(arg, "--ask-for-approval="):
			approval = ""
			p.YOLO = false
		case strings.HasPrefix(arg, "-p"), strings.HasPrefix(arg, "--profile"):
			p.YOLO = false
		case strings.HasPrefix(arg, "--dangerously-bypass-approvals-and-sandbox="), strings.HasPrefix(arg, "--permission"), arg == "--full-auto", arg == "--not-so-yolo", arg == "--approve-for-me", arg == "--auto", arg == "--yolo", arg == "--dangerously-bypass-approvals-and-sandbox":
			sandbox, approval = "", ""
			p.YOLO = false
		case arg == "--model" || strings.HasPrefix(arg, "--model=") || strings.HasPrefix(arg, "-m"):
			p.Model = ""
		case arg == "-c" || arg == "--config":
			if i+1 < len(args) {
				i++
				override = args[i]
			}
		case strings.HasPrefix(arg, "--config="):
			override = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-c"):
			override = strings.TrimPrefix(strings.TrimPrefix(arg, "-c"), "=")
		}
		key, _, ok := strings.Cut(override, "=")
		if ok {
			switch strings.TrimSpace(key) {
			case "sandbox_mode":
				sandbox = ""
				p.YOLO = false
			case "approval_policy":
				approval = ""
				p.YOLO = false
			case "model":
				p.Model = ""
			case "model_reasoning_effort":
				p.Effort = ""
			default:
				p.YOLO = false
			}
		}
	}
	var prefix []string
	if sandbox != "" {
		prefix = append(prefix, "--sandbox", sandbox)
	}
	if approval != "" {
		prefix = append(prefix, "--ask-for-approval", approval)
	}
	if p.YOLO {
		prefix = append(prefix, "--dangerously-bypass-approvals-and-sandbox")
	}
	if p.Model != "" {
		prefix = append(prefix, "--model", p.Model)
	}
	if p.Effort != "" {
		prefix = append(prefix, "-c", `model_reasoning_effort="`+p.Effort+`"`)
	}
	return append(prefix, args...)
}

func (a *App) permissions(args []string) int {
	if len(args) <= 1 {
		return a.effective(args)
	}
	return a.setPermissions(args, false)
}

func (a *App) setPermissions(args []string, legacy bool) int {
	n := args[0]
	var mode, sandbox, approval string
	yolo := false
	switch args[1] {
	case "standard", "inherited", "--clear":
		if len(args) != 2 {
			return 2
		}
		if args[1] == "standard" {
			mode = "standard"
		}
	case "custom":
		if len(args) != 4 {
			return 2
		}
		mode, sandbox, approval = "custom", args[2], args[3]
	case "yolo":
		if len(args) != 3 || args[2] != "--confirm" {
			a.reason = "confirmation_required"
			return 1
		}
		yolo = true
	default:
		return 2
	}
	code := 1
	err := a.transaction(a.preview, func(c *config.Config) error {
		pr, ok := c.Profiles[n]
		if !ok {
			a.reason = "unknown_profile"
			return errors.New("no profile")
		}
		old := pr.Preferences
		pr.Permission, pr.Sandbox, pr.Approval, pr.YOLO = mode, sandbox, approval, yolo
		if err := c.SetPreferences(n, pr.Preferences); err != nil {
			a.reason = "invalid_permissions"
			code = 2
			return err
		}
		if legacy {
			a.result = object{"name": n, "id": pr.ID, "model": pr.Model, "effort": pr.Effort, "yolo": pr.YOLO, "changed": old != pr.Preferences}
			return nil
		}
		d := tui.LaunchDefaults(pr)
		d["name"] = n
		d["id"] = pr.ID
		d["changed"] = old != pr.Preferences
		a.result = d
		return nil
	})
	if err != nil {
		return code
	}
	return 0
}

// Inspect the same launch arguments as run, without invoking Codex or echoing arbitrary config.
func describeArgs(pr config.Profile, args []string, d object) {
	inherited := pr
	inherited.Preferences = config.Preferences{}
	base := tui.LaunchDefaults(inherited)
	sb, ap := base["sandbox"].(string), base["approval"].(string)
	argv := preferenceArgs(pr.Preferences, args)
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--profile" || strings.HasPrefix(a, "--profile=") || strings.HasPrefix(a, "-p") {
			sb, ap = "Unknown", "Unknown"
			base["model"], base["effort"] = "", ""
			d["profile_layer_unresolved"] = true
		}
	}
	d["model"], d["effort"] = base["model"], base["effort"]
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			break
		}
		if arg == "--dangerously-bypass-approvals-and-sandbox" || arg == "--yolo" {
			sb, ap = "danger-full-access", "never"
			continue
		}
		if arg == "--approve-for-me" || arg == "--auto" || arg == "--full-auto" {
			sb, ap = "workspace-write", "Custom"
			continue
		}
		key, val, inline := strings.Cut(arg, "=")
		if len(arg) > 2 && arg[2] != '=' && arg[0] == '-' && strings.Contains("sacmp", arg[1:2]) {
			key, val, inline = arg[:2], arg[2:], true
		}
		switch key {
		case "-s", "--sandbox", "-a", "--ask-for-approval", "-m", "--model", "-c", "--config", "-p", "--profile":
			if !inline {
				if i+1 >= len(argv) {
					continue
				}
				i++
				val = argv[i]
			}
		default:
			continue
		}
		if key == "-c" || key == "--config" {
			key, val, _ = strings.Cut(val, "=")
			key = strings.TrimSpace(key)
			val = strings.Trim(strings.TrimSpace(val), "'\"")
		}
		switch key {
		case "profile":
			sb, ap = "Unknown", "Unknown"
			d["profile_layer_unresolved"] = true
		case "default_permissions":
			sb = "Custom"
		case "sandbox_mode", "-s", "--sandbox":
			sb = "Unknown"
			if val == "danger-full-access" || val == "read-only" || val == "workspace-write" {
				sb = val
			}
		case "approval_policy", "-a", "--ask-for-approval":
			ap = "Unknown"
			if val == "on-request" || val == "never" {
				ap = val
			}
		case "model", "-m", "--model":
			if (config.Preferences{Model: val}).Validate() == nil {
				d["model"] = val
			}
		case "model_reasoning_effort":
			if (config.Preferences{Effort: val}).Validate() == nil {
				d["effort"] = val
			}
		}
	}
	if sb != d["sandbox"] || ap != d["approval"] {
		d["sandbox"], d["approval"], d["yolo_source"] = sb, ap, "arguments"
		d["yolo"] = "Unknown"
		if sb == "danger-full-access" && ap == "never" {
			d["yolo"] = "On"
		} else if sb == "workspace-write" || sb == "read-only" || ap == "on-request" {
			d["yolo"] = "Off"
		}
	}
}
