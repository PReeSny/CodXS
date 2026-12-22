package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
)

type App struct {
	reason               string
	Out                  io.Writer
	Err                  io.Writer
	Version              string
	preview              bool
	result               any
	selected, expectedID string
	expectedPreferences  *config.Preferences
	isolated             bool
	internalView         bool
}

func New(version string) *App {
	return &App{Out: os.Stdout, Err: os.Stderr, Version: version}
}

func (a *App) Run(args []string) int {
	if len(args) == 0 {
		a.printHelp()
		return 0
	}
	if len(args) > 1 && args[len(args)-1] == "--json" {
		switch args[0] {
		case "list", "show", "current", "doctor", "capabilities":
			return a.automation(args[:len(args)-1])
		}
	}
	if args[0] == "--json" || args[0] == "--dry-run" {
		return a.automation(args)
	}
	switch args[0] {
	case "open":
		return a.open(args[1:])
	case "permissions", "identity", "effective", "workspace", "sharing", "settings", "catalog", "skills", "capabilities", "import", "rollback", "rename", "model", "effort", "yolo", "models", "limits", "account", "usage", "mcps", "instances", "bindings":
		return a.automation(args)
	case "help", "-h", "--help":
		a.printHelp()
		return 0
	case "version", "--version", "-v":
		fmt.Fprintf(a.Out, "CodXS %s\n", a.Version)
		return 0
	case "init":
		return a.cmdInit(args[1:])
	case "add":
		return a.cmdAdd(args[1:])
	case "remove", "rm":
		return a.cmdRemove(args[1:])
	case "list", "ls":
		return a.cmdList(args[1:])
	case "show":
		return a.cmdShow(args[1:])
	case "default":
		return a.cmdDefault(args[1:])
	case "bind":
		return a.cmdBind(args[1:])
	case "unbind":
		return a.cmdUnbind(args[1:])
	case "current":
		return a.cmdCurrent(args[1:])
	case "login":
		return a.cmdLogin(args[1:])
	case "logout":
		return a.cmdLogout(args[1:])
	case "status":
		return a.cmdStatus(args[1:])
	case "mcp":
		return a.cmdMCP(args[1:])
	case "session":
		return a.cmdSession(args[1:])
	case "daemon":
		return a.cmdDaemon(args[1:])
	case "dashboard":
		return a.cmdDashboard(args[1:])
	case "ui":
		return a.cmdUI(args[1:])
	case "run", "use":
		return a.cmdRun(args[1:])
	case "shell":
		return a.cmdShell(args[1:])
	case "doctor":
		return a.cmdDoctor(args[1:])
	case "config-path":
		return a.cmdConfigPath(args[1:])
	default:
		fmt.Fprintf(a.Err, "unknown command %q\n\n", args[0])
		a.printHelp()
		return 2
	}
}

func (a *App) printHelp() {
	fmt.Fprint(a.Out, `CodXS — Codex eXtended Sessions
Independent, open-source multi-account workspace manager for Codex.

  codxs [--json] [--dry-run] COMMAND [ARGS]

Quick start
  codxs                      Open Accounts and Settings
  codxs open                 Start the default workspace

Accounts and workspaces
  workspace list | default [NAME|--clear]
  add NAME | login NAME | import --home DIR NAME | remove NAME
  account NAME                  Authentication and plan
  identity NAME|--all           Check workspace grouping

Launch and execution
  open [NAME] [-- ARGS...]      Exact workspace or default, ignoring bindings
  open --id ID [ARGS...]         Open by registration ID
  run [--unmanaged] [--no-sharing] --id ID -- [ARGS...]
  --no-sharing                 Skip automatic resource sharing for this run only
  list | doctor | effective --id ID | limits --id ID
  settings expand never|last|remember|always
  settings [KEY VALUE]          Interface and launch preferences

Models and permissions
  models NAME | model NAME [ID|--clear] | effort NAME [LEVEL|--clear]
  permissions [NAME] | permissions NAME inherited|standard
  permissions NAME custom read-only|workspace-write on-request|never
  permissions NAME yolo --confirm    Unrestricted access

Usage and limits
  limits NAME|--all             Check partial and failed for collective reads

Shared resources
  sharing enabled on|off        Pause or resume sharing setup
  sharing source NAME|--clear | sharing recipient NAME on|off
  sharing mcp|skills|instructions|auto on|off | sharing status
  sharing preview | sharing sync REVIEW
  sharing sync REVIEW --adopt-instructions|--prepend-instructions NAME
  sharing sync REVIEW --keep-instructions|--restore-instructions NAME
  sharing sync REVIEW --remove-instructions|--rollback-instructions NAME
  Configure resources in Codex. Review protected changes in Settings.

Advanced and maintenance
  --json capabilities           Automation v1 and aliases
  doctor | version | help       Diagnostics, version and help
  See docs/CLI.md for advanced commands, legacy tools and rollback.
  Legacy yolo NAME on --confirm requires the same authorization.
`)
}

func (a *App) cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := config.Update(func(*config.Config) error { return nil }); err != nil {
		return a.fail(err)
	}
	path, _ := config.ConfigPath()
	fmt.Fprintf(a.Out, "Initialized CodXS at %s\n", path)
	return 0
}

func (a *App) cmdAdd(args []string) int {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	home := fs.String("home", "", "custom CODEX_HOME for this profile")
	description := fs.String("description", "", "profile description")
	bindPath := fs.String("bind", "", "bind a project path immediately")
	store := fs.String("credential-store", "file", "file, auto, or keyring")
	cloneConfig := fs.String("clone-config", "", "copy config.toml from another profile (never credentials)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(a.Err, "usage: codxs add [options] NAME")
		return 2
	}
	name := fs.Arg(0)
	if err := config.ValidateProfileName(name); err != nil {
		return a.fail(err)
	}
	profileHome := ""
	var syncID string
	err := a.transaction(a.preview, func(cfg *config.Config) error {
		for existing := range cfg.Profiles {
			if strings.EqualFold(existing, name) {
				return fmt.Errorf("profile %q already exists", name)
			}
		}
		var err error
		profileHome = *home
		if profileHome == "" {
			profileHome, err = config.DefaultProfileHome(name)
		}
		if err != nil {
			return err
		}
		profileHome, err = config.NativePath(profileHome)
		if err != nil {
			return err
		}
		if err = config.CheckUnique(cfg, "", profileHome); err != nil {
			return err
		}
		if _, e := os.Lstat(profileHome); !os.IsNotExist(e) {
			return errors.New("existing directory requires import")
		}
		if *cloneConfig != "" {
			return errors.New("whole config cloning disabled")
		}
		if *store != "file" {
			return errors.New("new profiles require file storage")
		}
		if err = inactive(name); err != nil {
			return err
		}
		if a.preview {
			a.result = map[string]any{"name": name, "home": profileHome}
			return nil
		}
		if err = os.MkdirAll(filepath.Dir(profileHome), 0700); err != nil {
			return err
		}
		if err = os.Mkdir(profileHome, 0700); err != nil {
			return err
		}
		if err := codex.EnsureProfileHome(profileHome, *store); err != nil {
			return err
		}
		newProfile := config.NewProfile(profileHome, *description)
		newProfile.Identity, err = config.DirectoryID(profileHome)
		if err != nil {
			return err
		}
		a.result = view(name, newProfile)
		if _, err := a.syncMCPProfile(newProfile, true, cfg.Sharing); err != nil {
			return err
		}
		cfg.Profiles[name] = newProfile
		// The registry lock orders competing first registrations.
		if s := cfg.Sharing; s != nil {
			if s.FirstManaged {
				s.FirstManaged = false
				if !s.Disabled && s.SourceID == "" {
					s.SourceID = newProfile.ID
				}
			}
			if s.Auto && !s.Disabled && s.SourceID != "" && s.SourceID != newProfile.ID {
				syncID = newProfile.ID
			}
		}
		if cfg.DefaultProfile == "" {
			cfg.DefaultProfile = name
		}
		if *bindPath != "" {
			normalized, err := config.NormalizePath(*bindPath)
			if err != nil {
				return err
			}
			cfg.Bindings[normalized] = name
		}
		return nil
	})
	if err != nil {
		return a.fail(err)
	}
	if syncID != "" {
		worker := App{Out: io.Discard, Err: io.Discard, selected: name, expectedID: syncID}
		worker.sharing([]string{"sync", "auto"})
	}
	fmt.Fprintf(a.Out, "Added profile %q\nCODEX_HOME: %s\n", name, profileHome)
	if *store == "keyring" {
		fmt.Fprintln(a.Out, "Warning: keyring storage can be shared outside this CODEX_HOME; file storage is safer for account isolation.")
	}
	return 0
}

func (a *App) cmdRemove(args []string) int {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	deleteHome := fs.Bool("delete-home", false, "delete the profile CODEX_HOME directory")
	yes := fs.Bool("yes", false, "skip confirmation when deleting profile home")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(a.Err, "usage: codxs remove [--delete-home --yes] NAME")
		return 2
	}
	name := fs.Arg(0)
	if *deleteHome && !*yes {
		return a.fail(errors.New("refusing to delete profile home without --yes"))
	}
	var profile config.Profile
	err := a.transaction(a.preview, func(cfg *config.Config) error {
		var ok bool
		profile, ok = cfg.Profiles[name]
		if !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		if *deleteHome {
			return errors.New("filesystem deletion disabled; remove registration only")
		}
		if err := inactive(name); err != nil {
			return err
		}
		a.result = view(name, profile)
		delete(cfg.Profiles, name)
		config.RemoveBindingsForProfile(cfg, name)
		if cfg.DefaultProfile == name {
			cfg.DefaultProfile = ""

		}
		return nil
	})
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.Out, "Removed profile %q\n", name)
	return 0
}

func (a *App) reportUnavailable(cfg *config.Config) {
	for _, n := range cfg.Unavailable {
		fmt.Fprintf(a.Err, "profile %s directory changed or unavailable\n", n)
	}
}

func (a *App) cmdList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	withStatus := fs.Bool("status", false, "include login status")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.LoadAvailable()
	if err != nil {
		return a.fail(err)
	}
	a.reportUnavailable(cfg)
	names := config.SortedProfileNames(cfg)
	if len(names) == 0 && len(cfg.Unavailable) > 0 {
		return 1
	}
	if len(names) == 0 {
		fmt.Fprintln(a.Out, "No profiles. Add one with: codxs add NAME")
		return 0
	}
	var runner *codex.Runner
	if *withStatus {
		runner, err = codex.Find()
		if err != nil {
			return a.fail(err)
		}
	}
	fmt.Fprintln(a.Out, "PROFILE\tDEFAULT\tSTATUS\tCODEX_HOME\tDESCRIPTION")
	for _, name := range names {
		p := cfg.Profiles[name]
		def := ""
		if cfg.DefaultProfile == name {
			def = "*"
		}
		status := "-"
		if *withStatus {
			_, code, capErr := runner.Capture(p.CodexHome, "", []string{"login", "status"})
			if capErr != nil {
				status = "error"
			} else if code == 0 {
				status = "logged-in"
			} else {
				status = "logged-out"
			}
		}
		fmt.Fprintf(a.Out, "%s\t%s\t%s\t%s\t%s\n", name, def, status, p.CodexHome, p.Description)
	}
	return 0
}

func (a *App) cmdShow(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(a.Err, "usage: codxs show NAME")
		return 2
	}
	cfg, err := config.LoadAvailable()
	if err != nil {
		return a.fail(err)
	}
	p, ok := cfg.Profiles[args[0]]
	if !ok {
		return a.fail(fmt.Errorf("profile %q does not exist", args[0]))
	}
	fmt.Fprintf(a.Out, "Profile: %s\nDefault: %t\nCODEX_HOME: %s\nDescription: %s\nCreated: %s\n", args[0], cfg.DefaultProfile == args[0], p.CodexHome, p.Description, p.CreatedAt)
	fmt.Fprintf(a.Out, "Model: %s\nEffort: %s\nPermissions: %s\n", p.Model, p.Effort, p.Mode())
	fmt.Fprintln(a.Out, "Bindings:")
	var roots []string
	for root, profile := range cfg.Bindings {
		if profile == args[0] {
			roots = append(roots, root)
		}
	}
	sort.Strings(roots)
	if len(roots) == 0 {
		fmt.Fprintln(a.Out, "  (none)")
	} else {
		for _, root := range roots {
			fmt.Fprintf(a.Out, "  %s\n", root)
		}
	}
	if len(p.ExcludedMCPServers) == 0 {
		fmt.Fprintln(a.Out, "Excluded shared MCP servers: (none)")
	} else {
		fmt.Fprintf(a.Out, "Excluded shared MCP servers: %s\n", strings.Join(p.ExcludedMCPServers, ", "))
	}
	return 0
}

func (a *App) cmdDefault(args []string) int {
	fs := flag.NewFlagSet("default", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	clear := fs.Bool("clear", false, "clear default profile")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *clear {
		if fs.NArg() != 0 {
			return a.fail(errors.New("--clear does not accept a profile name"))
		}
		if err := a.workspaceTransaction(a.preview, func(cfg *config.Config) error {
			cfg.DefaultProfile = ""
			return nil
		}); err != nil {
			return a.fail(err)
		}
		fmt.Fprintln(a.Out, "Default profile cleared")
		return 0
	}
	if fs.NArg() == 0 {
		cfg, err := config.LoadAvailable()
		if err != nil {
			return a.fail(err)
		}
		if cfg.DefaultProfile == "" {
			fmt.Fprintln(a.Out, "(none)")
		} else {
			fmt.Fprintln(a.Out, cfg.DefaultProfile)
		}
		return 0
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(a.Err, "usage: codxs default [NAME|--clear]")
		return 2
	}
	name := fs.Arg(0)
	if err := a.workspaceTransaction(a.preview, func(cfg *config.Config) error {
		return setDefaultWorkspace(cfg, name)
	}); err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.Out, "Default profile set to %q\n", name)
	return 0
}

func (a *App) cmdBind(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(a.Err, "usage: codxs bind PROFILE [PATH]")
		return 2
	}
	profile := args[0]
	path := "."
	if len(args) == 2 {
		path = args[1]
	}
	normalized, err := config.NormalizePath(path)
	if err != nil {
		return a.fail(err)
	}
	info, err := os.Stat(normalized)
	if err != nil {
		return a.fail(err)
	}
	if !info.IsDir() {
		return a.fail(fmt.Errorf("binding path is not a directory: %s", normalized))
	}
	if err := a.transaction(a.preview, func(cfg *config.Config) error {
		if _, ok := cfg.Profiles[profile]; !ok {
			return fmt.Errorf("profile %q does not exist", profile)
		}
		a.result = object{"profile": profile, "path": normalized}
		cfg.Bindings[normalized] = profile
		return nil
	}); err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.Out, "Bound %s -> %s\n", normalized, profile)
	return 0
}

func (a *App) cmdUnbind(args []string) int {
	if len(args) > 1 {
		fmt.Fprintln(a.Err, "usage: codxs unbind [PATH]")
		return 2
	}
	path := "."
	if len(args) == 1 {
		path = args[0]
	}
	normalized, err := config.NormalizePath(path)
	if err != nil {
		return a.fail(err)
	}
	if err := a.transaction(a.preview, func(cfg *config.Config) error {
		if _, ok := cfg.Bindings[normalized]; !ok {
			return fmt.Errorf("no exact binding exists for %s", normalized)
		}
		a.result = object{"path": normalized}
		delete(cfg.Bindings, normalized)
		return nil
	}); err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.Out, "Unbound %s\n", normalized)
	return 0
}

func (a *App) cmdCurrent(args []string) int {
	if len(args) > 1 {
		fmt.Fprintln(a.Err, "usage: codxs current [PATH]")
		return 2
	}
	path := "."
	if len(args) == 1 {
		path = args[0]
	}
	cfg, err := config.LoadAvailable()
	if err != nil {
		return a.fail(err)
	}
	profile, source, ok := config.ResolveProfile(cfg, path)
	if _, available := cfg.Profiles[profile]; !ok || !available {
		fmt.Fprintln(a.Out, "(none)")
		return 1
	}
	fmt.Fprintf(a.Out, "%s\t%s\n", profile, source)
	return 0
}

func (a *App) cmdLogin(args []string) int {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	device := fs.Bool("device", false, "use device-code login")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(a.Err, "usage: codxs login [--device] PROFILE")
		return 2
	}
	p, ok, err := a.profile(fs.Arg(0))
	if err != nil {
		return a.fail(err)
	}
	if !ok {
		return a.fail(fmt.Errorf("profile %q does not exist", fs.Arg(0)))
	}
	runner, err := codex.Find()
	if err != nil {
		return a.fail(err)
	}
	cmdArgs := []string{"login"}
	if *device {
		cmdArgs = append(cmdArgs, "--device-auth")
	}
	fmt.Fprintf(a.Out, "Using profile %q (%s)\n", fs.Arg(0), p.CodexHome)
	return a.runAndCode(runner, p.CodexHome, "", cmdArgs)
}

func (a *App) cmdLogout(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(a.Err, "usage: codxs logout PROFILE")
		return 2
	}
	p, ok, err := a.profile(args[0])
	if err != nil {
		return a.fail(err)
	}
	if !ok {
		return a.fail(fmt.Errorf("profile %q does not exist", args[0]))
	}
	if p.External {
		fmt.Fprint(a.Err, "This also signs out the original Codex installation. Type yes to continue: ")
		var reply string
		if _, err = fmt.Fscanln(os.Stdin, &reply); err != nil || reply != "yes" {
			return a.fail(errors.New("logout canceled"))
		}
	}
	runner, err := codex.Find()
	if err != nil {
		return a.fail(err)
	}
	code := 1
	if err = config.WithProfile(args[0], p, func() error {
		code = a.runAndCode(runner, p.CodexHome, "", []string{"logout"})
		return nil
	}); err != nil {
		return a.fail(err)
	}
	return code
}

func (a *App) cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	all := fs.Bool("all", false, "check all profiles")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.LoadAvailable()
	if err != nil {
		return a.fail(err)
	}
	runner, err := codex.Find()
	if err != nil {
		return a.fail(err)
	}
	var names []string
	if *all {
		if fs.NArg() != 0 {
			return a.fail(errors.New("--all does not accept a profile name"))
		}
		names = config.SortedProfileNames(cfg)
	} else if fs.NArg() == 1 {
		names = []string{fs.Arg(0)}
	} else if fs.NArg() == 0 {
		cwd, _ := os.Getwd()
		name, _, ok := config.ResolveProfile(cfg, cwd)
		if !ok {
			return a.fail(errors.New("no profile selected; provide a profile, bind this project, or set a default"))
		}
		names = []string{name}
	} else {
		fmt.Fprintln(a.Err, "usage: codxs status [PROFILE|--all]")
		return 2
	}
	overall := 0
	if *all && len(cfg.Unavailable) > 0 {
		a.reportUnavailable(cfg)
		overall = 1
	}
	for _, name := range names {
		p, ok := cfg.Profiles[name]
		if !ok {
			fmt.Fprintf(a.Err, "%s: profile does not exist\n", name)
			overall = 1
			continue
		}
		_, code, capErr := runner.Capture(p.CodexHome, "", []string{"login", "status"})
		if capErr != nil {
			fmt.Fprintf(a.Err, "%s: %v\n", name, capErr)
			overall = 1
			continue
		}
		state := "logged-out"
		if code == 0 {
			state = "logged-in"
		} else {
			overall = 1
		}
		fmt.Fprintf(a.Out, "%s: %s\n", name, state)
	}
	return overall
}

func (a *App) cmdDoctor(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(a.Err, "usage: codxs doctor")
		return 2
	}
	issues := 0
	path, err := config.ConfigPath()
	if err != nil {
		fmt.Fprintf(a.Err, "[FAIL] config path: %v\n", err)
		issues++
	} else {
		fmt.Fprintf(a.Out, "[OK] config path: %s\n", path)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(a.Err, "[FAIL] config load: %v\n", err)
		return 1
	}
	runner, err := codex.Find()
	if err != nil {
		fmt.Fprintf(a.Err, "[FAIL] Codex CLI: %v\n", err)
		issues++
	} else {
		output, code, capErr := runner.Capture("", "", []string{"--version"})
		if capErr != nil || code != 0 {
			fmt.Fprintf(a.Err, "[FAIL] Codex CLI executable: %s\n", runner.Executable)
			issues++
		} else {
			fmt.Fprintf(a.Out, "[OK] Codex CLI: %s (%s)\n", runner.Executable, singleLine(output))
		}
	}
	if len(cfg.Profiles) == 0 {
		fmt.Fprintln(a.Out, "[WARN] no profiles configured")
	}
	managerHome, managerHomeErr := config.ManagerConfigDir()
	var daemonManager *appserver.Manager
	if managerHomeErr != nil {
		fmt.Fprintf(a.Err, "[FAIL] app-server runtime path: %v\n", managerHomeErr)
		issues++
	} else if runner != nil {
		daemonManager, err = appserver.NewManager(managerHome)
		if err != nil {
			fmt.Fprintf(a.Err, "[FAIL] app-server manager: %v\n", err)
			issues++
		} else {
			fmt.Fprintf(a.Out, "[OK] private runtime path: %s\n", filepath.Join(managerHome, "runtime"))
		}
	}
	sharedPath, pathErr := config.SharedCodexHome()
	if pathErr != nil {
		fmt.Fprintf(a.Err, "[FAIL] shared MCP config path: %v\n", pathErr)
		issues++
	} else if servers, serverErr := catalogNames(); serverErr != nil {
		fmt.Fprintf(a.Err, "[FAIL] shared MCP config: %v\n", serverErr)
		issues++
	} else {
		fmt.Fprintf(a.Out, "[OK] shared MCP config: %s (%d server(s))\n", sharedPath, len(servers))
	}
	source := cfg.SharingSource()
	for _, name := range config.SortedProfileNames(cfg) {
		p := cfg.Profiles[name]
		info, statErr := os.Stat(p.CodexHome)
		if statErr != nil || !info.IsDir() {
			fmt.Fprintf(a.Err, "[FAIL] %s: CODEX_HOME missing: %s\n", name, p.CodexHome)
			issues++
			continue
		}
		configToml := filepath.Join(p.CodexHome, "config.toml")
		stores, readErr := codex.ReadCredentialStores(configToml)
		if readErr != nil {
			fmt.Fprintf(a.Err, "[FAIL] %s: cannot read credential stores from %s: %v\n", name, configToml, readErr)
			issues++
			continue
		}
		if stores.CLI == "file" {
			fmt.Fprintf(a.Out, "[OK] %s: isolated file credential store\n", name)
		} else {
			fmt.Fprintf(a.Out, "[WARN] %s: credential store is %q, not explicitly file-based\n", name, stores.CLI)
		}
		if stores.MCPOAuth == "file" {
			fmt.Fprintf(a.Out, "[OK] %s: isolated MCP OAuth credential store\n", name)
		} else {
			fmt.Fprintf(a.Out, "[WARN] %s: MCP OAuth credential store is %q, not explicitly file-based\n", name, stores.MCPOAuth)
		}
		if daemonManager != nil {
			if daemonManager.Supported(p.CodexHome) {
				fmt.Fprintf(a.Out, "[OK] %s: Codex supports managed app-server remote mode (experimental)\n", name)
			} else {
				fmt.Fprintf(a.Out, "[WARN] %s: installed Codex lacks managed app-server remote capability; runs stay unmanaged\n", name)
			}
			health := daemonManager.Status(context.Background(), name)
			switch {
			case health.Healthy:
				fmt.Fprintf(a.Out, "[OK] %s: app-server healthy (pid=%d, %s)\n", name, health.PID, health.Endpoint)
			case health.Running:
				fmt.Fprintf(a.Err, "[FAIL] %s: app-server unhealthy: %s\n", name, health.Error)
				issues++
			default:
				fmt.Fprintf(a.Out, "[WARN] %s: app-server is not running (starts on demand)\n", name)
			}
		}
		if policy := cfg.Sharing; policy != nil {
			switch {
			case source != "" && name == source:
				if err := sharedmcp.CheckSourceMCP(p.CodexHome); err != nil {
					fmt.Fprintf(a.Err, "[FAIL] %s: shared MCP source check: %v\n", name, err)
					issues++
				} else {
					fmt.Fprintf(a.Out, "[OK] %s: shared MCP source\n", name)
				}
				continue
			case policy.Disabled || !policy.MCP || source == "" || policy.Excluded[p.ID] || p.External:
				continue
			}
		}
		if result, syncErr := a.syncMCPProfile(p, false); syncErr != nil {
			fmt.Fprintf(a.Err, "[FAIL] %s: shared MCP sync check: %v\n", name, syncErr)
			issues++
		} else if result.Changed {
			if cfg.Sharing != nil {
				fmt.Fprintf(a.Out, "[WARN] %s: shared MCP configuration is out of sync; run codxs sharing preview\n", name)
			} else {
				fmt.Fprintf(a.Out, "[WARN] %s: shared MCP configuration is out of sync; run codxs mcp sync %s\n", name, name)
			}
		} else {
			fmt.Fprintf(a.Out, "[OK] %s: shared MCP configuration synchronized\n", name)
		}
	}
	for root, profile := range cfg.Bindings {
		if _, ok := cfg.Profiles[profile]; !ok {
			fmt.Fprintf(a.Err, "[FAIL] binding %s references missing profile %s\n", root, profile)
			issues++
		}
	}
	if issues > 0 {
		fmt.Fprintf(a.Err, "Doctor found %d issue(s).\n", issues)
		return 1
	}
	fmt.Fprintln(a.Out, "Doctor found no blocking issues.")
	return 0
}

func (a *App) cmdConfigPath(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(a.Err, "usage: codxs config-path")
		return 2
	}
	path, err := config.ConfigPath()
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintln(a.Out, path)
	return 0
}

func (a *App) profile(name string) (config.Profile, bool, error) {
	cfg, err := config.LoadAvailable()
	if err != nil {
		return config.Profile{}, false, err
	}
	p, ok := cfg.Profiles[name]
	return p, ok, nil
}

func (a *App) fail(err error) int {
	fmt.Fprintf(a.Err, "error: %v\n", err)
	return 1
}

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
