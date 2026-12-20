package tui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
)

// Only these fixed messages may cross from launch errors to the UI.
type LaunchIssue string

func (issue LaunchIssue) Error() string {
	if msg := codex.Problem(issue).Error(); msg != "" {
		return msg
	}
	switch issue {
	case "sharing":
		return "Sync failed · check the source and recipients in Shared Resources"
	case "directory":
		return "Directory unavailable · reopen CodXS in an accessible folder"
	case "registry":
		return "Cannot read CodXS settings · check access and reopen CodXS"
	case "changed":
		return "Workspace or permissions changed · use Commands → Refresh all and select again"
	case "identity":
		return "Sign-in changed · use Commands → Refresh all and check the selected workspace"
	case "config":
		return "Cannot read workspace settings · check its folder and config.toml"
	case "native":
		return "Cannot start Codex · check codex.exe and folder access"
	case "session":
		return "Session sync failed · check project access with codxs session status"
	case "exit":
		return "Codex exited with an error · check sign-in, model and permissions"
	}
	return "Cannot start Codex · run codxs doctor to check the installation"
}

func launchNotice(err error) string {
	var issue LaunchIssue
	if errors.As(err, &issue) {
		return issue.Error()
	}
	return LaunchIssue("").Error()
}

var errTerminal = errors.New("native terminal unavailable")

// Pass the installed entry point and permanent ID as separate arguments.
// The child resolves its own registry and runs the normal open preflight.
func terminalArgs(host, mode, cwd, codxs, id string) []string {
	if id == "" || (mode != "tab" && mode != "window") {
		return nil
	}
	var args []string
	switch host {
	case "wt":
		if strings.ContainsAny(cwd+codxs+id, ";\r\n") {
			return nil
		}
		target := "0"
		if mode == "window" {
			target = "new"
		}
		args = []string{"-w", target, "new-tab", "-d", cwd}
	case "wezterm":
		args = []string{"cli", "spawn"}
		if mode == "window" {
			args = append(args, "--new-window")
		}
		args = append(args, "--cwd", cwd, "--")
	default:
		return nil
	}
	return append(args, codxs, "open", "--id", id)
}

func nativeTerminal(mode, ancestor string) (string, string) {
	if runtime.GOOS != "windows" {
		return "", ""
	}
	image := strings.ToLower(filepath.Base(ancestor))
	gui := os.Getenv("WEZTERM_EXECUTABLE")
	wez := (image == "wezterm-gui.exe" || image == "wezterm-mux-server.exe") &&
		strings.EqualFold(filepath.Dir(ancestor), filepath.Dir(gui))
	if (mode != "window" || wez) && os.Getenv("WEZTERM_PANE") != "" && os.Getenv("WEZTERM_UNIX_SOCKET") != "" {

		// Windows launched by wezterm cli spawn can report the CLI itself.
		if mode == "window" && filepath.IsAbs(gui) && strings.EqualFold(filepath.Base(gui), "wezterm.exe") {
			return "wezterm", gui
		}
		if filepath.IsAbs(gui) && (strings.EqualFold(filepath.Base(gui), "wezterm-gui.exe") || strings.EqualFold(filepath.Base(gui), "wezterm-mux-server.exe")) {
			return "wezterm", filepath.Join(filepath.Dir(gui), "wezterm.exe")
		}
	}
	// Other hosts also ship binaries called wt.exe. Only use the Windows app alias.
	if dir := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(dir) && os.Getenv("WT_SESSION") != "" && (mode != "window" || image == "windowsterminal.exe") {
		return "wt", filepath.Join(dir, "Microsoft", "WindowsApps", "wt.exe")
	}
	return "", ""
}

func openTerminal(parent context.Context, mode, name string, pr config.Profile) error {
	var ancestor string
	if mode == "window" {
		ancestor = windowAncestor()
	}
	host, bin := nativeTerminal(mode, ancestor)
	codxs, err := os.Executable()
	if err != nil || pr.ID == "" || !strings.EqualFold(filepath.Base(codxs), "codxs.exe") {
		return errTerminal
	}
	cwd, err := os.Getwd()
	if err != nil {
		return LaunchIssue("directory")
	}
	args := terminalArgs(host, mode, cwd, codxs, pr.ID)
	if len(args) == 0 && mode != "window" {
		return errTerminal
	}
	cfg, err := config.LoadAvailable()
	if err != nil {
		return LaunchIssue("registry")
	}
	current := cfg.Profiles[name]
	if current.ID != pr.ID || current.StartDir != pr.StartDir || current.Preferences != pr.Preferences || current.CodexHome != pr.CodexHome {
		return LaunchIssue("changed")
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	return dispatchTerminal(ctx, mode, bin, args, func() error {
		return systemWindow(codxs, cwd, pr.ID)
	})
}

func dispatchTerminal(ctx context.Context, mode, bin string, args []string, fallback func() error) error {
	if len(args) != 0 {
		if exec.CommandContext(ctx, bin, args...).Run() == nil {
			return nil
		}
	}
	// A timeout leaves delivery uncertain. Never dispatch a second session.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if mode == "window" {
		return fallback()
	}
	return errTerminal
}
