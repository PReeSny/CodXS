package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
)

func (a *App) cmdMCP(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		a.printMCPHelp()
		return 0
	}
	subcommand, rest := args[0], args[1:]
	switch subcommand {
	case "path":
		if len(rest) != 0 {
			return a.fail(errors.New("usage: codxs mcp path"))
		}
		path, err := config.SharedMCPConfigPath()
		if err != nil {
			return a.fail(err)
		}
		fmt.Fprintln(a.Out, filepath.Join(filepath.Dir(path), "catalog.json"))
		return 0
	case "exclude", "include":
		return a.cmdMCPInclusion(subcommand, rest)
	case "login", "logout":
		return a.cmdMCPAuth(subcommand, rest)
	case "preview", "sync", "add", "remove", "list", "get", "create", "edit", "drop", "inspect", "import", "diagnose", "rollback":
		return a.automation(append([]string{"mcp"}, args...))
	default:
		fmt.Fprintf(a.Err, "unknown mcp command %q\n\n", subcommand)
		a.printMCPHelp()
		return 2
	}
}

func (a *App) printMCPHelp() {
	fmt.Fprint(a.Out, `Manage MCP definitions across workspaces. Use mcps NAME for live status.

Usage:
  codxs mcp create|edit NAME SPEC
  codxs mcp inspect|drop NAME
  codxs mcp rollback [REV]
  codxs mcp include|exclude WORKSPACE NAME   (legacy)
  codxs mcp add NAME -- COMMAND [ARGS...]
  codxs mcp add NAME --url URL [--bearer-token-env-var VARIABLE]
  codxs mcp remove NAME
  codxs mcp list
  codxs mcp get NAME
  codxs mcp preview [WORKSPACE]
  codxs mcp sync [WORKSPACE|--all]
  codxs mcp import NAME FILE
  codxs mcp diagnose [WORKSPACE]
  codxs mcp login WORKSPACE NAME [CODEX_MCP_LOGIN_ARGS...]
  codxs mcp logout WORKSPACE NAME [ARGS...]
  codxs mcp path

Examples:
  codxs mcp add context7 -- npx -y @upstash/context7-mcp
  codxs mcp add docs --url https://example.com/mcp --bearer-token-env-var DOCS_TOKEN
  codxs mcp login work github --scopes repo
`)
}

func (a *App) cmdMCPInclusion(action string, args []string) int {
	if len(args) != 2 {
		fmt.Fprintf(a.Err, "usage: codxs mcp %s PROFILE SERVER\n", action)
		return 2
	}
	name, server := args[0], args[1]
	if action == "exclude" {
		names, err := catalogNames()
		if err != nil {
			return a.fail(err)
		}
		found := false
		for _, candidate := range names {
			if candidate == server {
				found = true
				break
			}
		}
		if !found {
			return a.fail(fmt.Errorf("shared MCP server %q does not exist", server))
		}
	}
	if server == "" {
		return 2
	}
	if err := config.Transaction(a.preview, func(cfg *config.Config) error {
		p, ok := cfg.Profiles[name]
		if !ok {
			return fmt.Errorf("profile %q does not exist", name)
		}
		p = config.SetMCPExcluded(p, server, action == "exclude")
		a.result = object{"name": name, "id": p.ID, "external": p.External, "excluded": p.ExcludedMCPServers}
		if s := cfg.Sharing; s == nil {
			if _, err := a.syncMCPProfile(p, !a.preview, nil); err != nil {
				return err
			}
		} else if !p.External && !s.Disabled && s.MCP && !s.Excluded[p.ID] && cfg.SharingSource() != "" {
			root, err := config.SharedCodexHome()
			if err != nil {
				return err
			}
			if err = sharedmcp.Locked(root, func(c *sharedmcp.Catalog) error {
				_, e := c.SyncMCP(p.CodexHome, p.ExcludedMCPServers, !a.preview)
				return e
			}); err != nil {
				return err
			}
		}
		cfg.Profiles[name] = p
		return nil
	}); err != nil {
		return a.fail(err)
	}
	verb := "Excluded"
	if action == "include" {
		verb = "Included"
	}
	fmt.Fprintf(a.Out, "%s shared MCP server %q for profile %q\n", verb, server, name)
	return 0
}

func (a *App) cmdMCPAuth(subcommand string, args []string) int {
	if len(args) < 2 {
		fmt.Fprintf(a.Err, "usage: codxs mcp %s PROFILE NAME [CODEX_MCP_%s_ARGS...]\n", subcommand, strings.ToUpper(subcommand))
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
	if _, err := a.syncMCPProfile(p, true, cfg.Sharing); err != nil {
		return a.fail(err)
	}
	runner, err := codex.Find()
	if err != nil {
		return a.fail(err)
	}
	return a.runAndCode(runner, p.CodexHome, "", append([]string{"mcp", subcommand}, args[1:]...))
}

func (a *App) syncMCPProfile(profile config.Profile, write bool, policy ...*config.Sharing) (sharedmcp.Result, error) {
	var r sharedmcp.Result
	// Source-based sharing runs only through a reviewed plan. Keep legacy
	// inheritance for installations that have never configured it.
	if len(policy) > 0 && policy[0] != nil {
		return r, nil
	}
	if profile.External {
		return r, nil
	}
	root, err := config.SharedCodexHome()
	if err != nil {
		return r, err
	}
	if err = config.CheckCatalogHome(profile.CodexHome); err != nil {
		return r, err
	}
	err = sharedmcp.Locked(root, func(c *sharedmcp.Catalog) error {
		var e error
		if write {
			if _, e = c.SyncMCP(profile.CodexHome, profile.ExcludedMCPServers, false); e != nil {
				return e
			}
			if e = codex.EnsureMCPOAuthCredentialStore(profile.CodexHome); e != nil {
				return e
			}
		}
		r, e = c.SyncMCP(profile.CodexHome, profile.ExcludedMCPServers, write)
		if e != nil {
			return e
		}
		if write {
			sp, e := c.SyncSkills(profile.CodexHome, true)
			if e != nil || len(sp.Conflicts) > 0 {
				return errors.New("skill collision or incomplete sync; inspect skills diagnose")
			}
		}
		return nil
	})
	return r, err
}
