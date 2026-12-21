package cli

import (
	"errors"
	"io"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/tui"
)

// A new worker keeps the CLI envelope, result and diagnostics local to each request.
func (a *App) operation(name, id string, args ...string) (any, error) {
	worker := App{internalView: true, Version: a.Version, Out: io.Discard, Err: io.Discard, selected: name, expectedID: id}
	if args[0] == "--dry-run" {
		worker.preview = true
		args = args[1:]
	}
	if worker.perform(args[0], args[1:]) != 0 {
		if worker.reason != "" {
			return nil, errors.New(worker.reason)
		}
		return nil, errors.New("operation unavailable")
	}
	return worker.result, nil
}

func (a *App) transaction(preview bool, fn func(*config.Config) error) error {
	return config.Transaction(preview, a.checkedSelection(fn))
}

func (a *App) workspaceTransaction(preview bool, fn func(*config.Config) error) error {
	return config.WorkspaceTransaction(preview, a.checkedSelection(fn))
}

func (a *App) checkedSelection(fn func(*config.Config) error) func(*config.Config) error {
	return func(c *config.Config) error {
		if a.expectedID != "" && c.Profiles[a.selected].ID != a.expectedID {
			return errors.New("selection changed")
		}
		return fn(c)
	}
}

func (a *App) launch(name, id string, prefs config.Preferences, isolated bool) error {
	worker := App{Version: a.Version, Out: a.Out, Err: io.Discard, selected: name, expectedID: id}
	worker.expectedPreferences = &prefs
	worker.isolated = isolated
	if worker.cmdRun([]string{"--unmanaged", "--project", ".", name, "--", "--no-daemon"}) != 0 {
		return tui.LaunchIssue(worker.reason)
	}
	return nil
}
