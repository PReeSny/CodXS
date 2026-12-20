package cli

import (
	"errors"
	"io"
	"slices"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/tui"
)

// Unlike run, a bare open never resolves project bindings. Named shortcuts are
// pinned to registration IDs so renaming or reusing a name cannot redirect them.
func (a *App) open(args []string) int {
	cfg, err := config.LoadAvailable()
	if err != nil {
		return a.fail(err)
	}
	pinned := len(args) >= 2 && args[0] == "--id"
	name := cfg.DefaultProfile
	switch {
	case len(args) == 0:
	case args[0] == "--":
		args = args[1:]
	case args[0] == "--id":
		if !pinned {
			return 2
		}
		name, err = cfg.NameByID(args[1])
		if err != nil {
			return a.fail(err)
		}
		args = args[2:]
	case len(args) == 1 || args[1] == "--":
		name = args[0]
		args = args[min(2, len(args)):]
	default:
		return 2
	}
	pr, ok := cfg.Profiles[name]
	if !ok || pr.ID == "" {
		return a.fail(errors.New("workspace unavailable or no default selected"))
	}
	worker := App{Version: a.Version, Out: io.Discard, Err: a.Err, expectedID: pr.ID, selected: name, expectedPreferences: &pr.Preferences, isolated: true}
	if !slices.Contains(args, "--no-daemon") {
		args = append([]string{"--no-daemon"}, args...)
	}
	launchArgs := []string{"--unmanaged"}
	if pinned {
		worker.Err = io.Discard
		// The terminal already starts in the directory selected by the launcher.
		launchArgs = append(launchArgs, "--project", ".")
	}
	launchArgs = append(launchArgs, name, "--")
	code := worker.cmdRun(append(launchArgs, args...))
	if pinned && code != 0 {
		a.fail(tui.LaunchIssue(worker.reason))
	}
	return code
}

func (a *App) preflight(cfg *config.Config, name string, p config.Profile) error {
	s := cfg.Sharing
	// No source means no distribution. syncMCPProfile still sees the policy
	// and cannot fall back to the legacy catalog. A configured source still
	// requires the reviewed plan before automatic launch-time distribution.
	if s == nil || s.Disabled || !s.Auto || !s.MCP && !s.Skills && !s.Instructions || cfg.SharingSource() == "" {
		return nil
	}
	if !s.Approved {
		return nil
	}
	worker := App{Out: io.Discard, Err: io.Discard, expectedID: p.ID, selected: name}
	if worker.sharing([]string{"sync", "auto"}) != 0 {
		return tui.LaunchIssue("sharing")
	}
	d := worker.result.(object)
	// A changed source revokes approval before projection. Keep using the
	// local configuration, but still revalidate the launch target below.
	if d["status"] == "Sync failed" {
		return tui.LaunchIssue("sharing")
	}
	current, e := config.LoadAvailable()
	if e != nil || current.Profiles[name].ID != p.ID || current.Profiles[name].Preferences != p.Preferences || current.Profiles[name].CodexHome != p.CodexHome || current.Profiles[name].StartDir != p.StartDir || current.DefaultProfile != cfg.DefaultProfile {
		return tui.LaunchIssue("changed")
	}
	return nil
}

func (a *App) effective(args []string) int {
	args, overrides := splitDoubleDash(args)
	if len(args) > 1 {
		return 2
	}
	c, e := config.Load()
	if e != nil {
		return 1
	}
	n := c.DefaultProfile
	if len(args) == 1 {
		n = args[0]
	}
	pr, ok := c.Profiles[n]
	if !ok || a.expectedID != "" && pr.ID != a.expectedID {
		a.reason = "unknown_profile"
		return 1
	}
	d := tui.LaunchDefaults(pr)
	if len(overrides) > 0 {
		describeArgs(pr, overrides, d)
	}
	d["name"] = n
	d["id"] = pr.ID
	d["default"] = n == c.DefaultProfile
	a.result = d
	return 0
}
