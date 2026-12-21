package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/session"
	"github.com/PReeSny/codxs/internal/tui"
)

func (a *App) cmdRun(args []string) int {
	// Record only a fixed stage for the TUI. Native diagnostics may contain
	// registration names, arguments and local paths.
	a.reason = "directory"
	before, passthrough := splitDoubleDash(args)
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(a.Err)
	var id string
	var byID bool
	fs.Func("id", "exact workspace registration ID", func(value string) error {
		if byID || value == "" {
			return errors.New("provide a single non-empty workspace ID")
		}
		id, byID = value, true
		return nil
	})
	project := fs.String("project", "", "working directory used for profile resolution and Codex")
	unmanaged := fs.Bool("unmanaged", false, "run Codex directly without the managed app-server")
	noSharing := fs.Bool("no-sharing", false, "skip automatic resource sharing for this run only")
	if err := fs.Parse(before); err != nil {
		return 2
	}
	if fs.NArg() > 1 || byID && fs.NArg() != 0 {
		fmt.Fprintln(a.Err, "usage: codxs run [--unmanaged] [--no-sharing] [--project PATH] [PROFILE | --id ID] -- [CODEX_ARGS...]")
		return 2
	}
	cwd := *project
	var err error
	if cwd == "" {
		cwd, err = os.Getwd()
	} else {
		cwd, err = config.NormalizePath(cwd)
	}
	if err != nil {
		return a.fail(err)
	}
	a.reason = "registry"
	cfg, err := config.LoadAvailable()
	if err != nil {
		return a.fail(err)
	}
	profileName, source := "", "explicit"
	if byID {
		profileName, err = cfg.NameByID(id)
		if err != nil {
			return a.fail(err)
		}
	} else if fs.NArg() == 1 {
		profileName = fs.Arg(0)
		if profileName == "" {
			return a.fail(errors.New("explicit profile is empty"))
		}
	} else {
		var ok bool
		profileName, source, ok = config.ResolveProfile(cfg, cwd)
		if !ok {
			return a.fail(errors.New("no profile selected; provide one, bind this project, or set a default"))
		}
	}
	a.reason = "changed"
	p, ok := cfg.Profiles[profileName]
	if !ok || (a.expectedID != "" && p.ID != a.expectedID) {
		return a.fail(fmt.Errorf("profile %q does not exist or changed", profileName))
	}
	a.reason = "directory"
	if p.StartDir != "" && *project == "" && (fs.NArg() == 1 || byID) {
		if info, e := os.Stat(p.StartDir); e != nil || !info.IsDir() {
			return a.fail(errors.New("startup directory unavailable"))
		}
		cwd = p.StartDir
	}
	a.reason = "changed"
	if a.expectedPreferences != nil && *a.expectedPreferences != p.Preferences {
		return a.fail(errors.New("profile permissions changed"))
	}
	if hasRemoteArgument(passthrough) {
		return a.fail(errors.New("external remote endpoints are disabled"))
	}
	if !*noSharing {
		if err := a.preflight(cfg, profileName, p); err != nil {
			var issue tui.LaunchIssue
			if errors.As(err, &issue) {
				a.reason = string(issue)
			}
			return a.fail(err)
		}
		if _, err := a.syncMCPProfile(p, true, cfg.Sharing); err != nil {
			fmt.Fprintln(a.Err, "CodXS: shared resources not updated · check configuration")
		}
	}
	a.reason = "registry"
	managerHome, err := config.ManagerConfigDir()
	if err != nil {
		return a.fail(err)
	}
	a.reason = "session"
	sessionRoot, _, sessionErr := session.FindProject(cwd)
	sessionEnabled := sessionErr == nil && !p.External && p.Group == "" && !a.isolated && !byID
	if sessionErr != nil && !errors.Is(sessionErr, session.ErrNotInitialized) {
		return a.fail(sessionErr)
	}
	var beforeSessions map[string]bool
	if sessionEnabled {
		if result, err := session.Sync(session.Options{
			ProjectRoot: sessionRoot, ProfileHome: p.CodexHome, ManagerHome: managerHome, OnlyEligible: true,
		}); err != nil {
			a.printSessionResult(result)
			return a.fail(err)
		} else {
			a.printSessionResult(result)
		}
		beforeSessions, err = session.SnapshotProfile(p.CodexHome, sessionRoot)
		if err != nil {
			return a.fail(err)
		}
	}
	a.reason = "native"
	runner, err := codex.Find()
	if err != nil {
		var problem codex.Problem
		if errors.As(err, &problem) {
			a.reason = string(problem)
		}
		return a.fail(err)
	}
	runArgs := preferenceArgs(p.Preferences, passthrough)
	var extraEnv map[string]string
	if !*unmanaged && supportsManagedRemote(passthrough) {
		manager, managerErr := appserver.NewManager(managerHome)
		if managerErr != nil {
			return a.fail(managerErr)
		}
		if manager.Supported(p.CodexHome) {
			health, startErr := startSelected(manager, profileName, p)
			if startErr != nil {
				return a.fail(fmt.Errorf("managed app-server failed: %w (use --unmanaged to run directly)", startErr))
			}
			token, readErr := os.ReadFile(health.TokenFile)
			if readErr != nil {
				return a.fail(fmt.Errorf("read managed app-server token: %w", readErr))
			}
			// The app-server is long-lived and its process directory is unrelated
			// to this invocation. Pass the working root through Codex's CLI so
			// remote thread creation cannot inherit the daemon's directory.
			runArgs = managedRemoteArgs(health.Endpoint, codexRunArgs(cwd, runArgs))
			extraEnv = map[string]string{appserver.RemoteTokenEnv: string(token), appserver.ManagedRemoteEnv: "1"}
			fmt.Fprintf(a.Out, "CodXS: managed app-server pid=%d endpoint=%s\n", health.PID, health.Endpoint)
		} else {
			fmt.Fprintln(a.Out, "CodXS: installed Codex does not support managed remote mode; running unmanaged")
		}
	} else {
		fmt.Fprintln(a.Out, "CodXS: unmanaged task (remote mode disabled or unsupported for this subcommand)")
	}
	if !byID && a.expectedID == "" {
		fmt.Fprintf(a.Out, "CodXS: profile=%s source=%s CODEX_HOME=%s\n", profileName, source, p.CodexHome)
	}
	if len(passthrough) == 0 || len(passthrough) == 1 && passthrough[0] == "--no-daemon" {
		runner.Observe = tui.ObserveSession(p, managerHome)
	}
	runErr := runner.RunWithEnv(p.CodexHome, cwd, runArgs, extraEnv)
	var exitErr *codex.ExitError
	if errors.As(runErr, &exitErr) {
		a.reason = "exit"
	}
	runCode := codexExitCode(runErr, a.Err)
	if sessionEnabled {
		afterSessions, snapshotErr := session.SnapshotProfile(p.CodexHome, sessionRoot)
		var postErr error
		if snapshotErr != nil {
			postErr = snapshotErr
		} else {
			result, syncErr := session.Sync(session.Options{
				ProjectRoot: sessionRoot, ProfileHome: p.CodexHome, ManagerHome: managerHome,
				Eligible: session.NewSessions(beforeSessions, afterSessions), OnlyEligible: true,
			})
			a.printSessionResult(result)
			postErr = syncErr
		}
		if postErr != nil {
			fmt.Fprintf(a.Err, "error: post-run session sync: %v\n", postErr)
			if runCode == 0 {
				a.reason = "session"
				runCode = 1
			}
		}
	}
	return runCode
}

func codexExitCode(err error, errorOutput io.Writer) int {
	if err == nil {
		return 0
	}
	var exitErr *codex.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	fmt.Fprintf(errorOutput, "error: %v\n", err)
	return 1
}

func (a *App) cmdShell(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(a.Err, "usage: codxs shell PROFILE")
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
	shell, shellArgs := "", []string{}
	if runtime.GOOS == "windows" {
		shell = os.Getenv("COMSPEC")
		if shell == "" {
			shell = "cmd.exe"
		}
	} else {
		shell = os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/sh"
		}
		shellArgs = []string{"-i"}
	}
	cmd := exec.Command(shell, shellArgs...)
	cmd.Env = codex.EnvWithCodexHome(os.Environ(), p.CodexHome)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	fmt.Fprintf(a.Out, "Opening shell for profile %q; CODEX_HOME=%s\n", args[0], p.CodexHome)
	fmt.Fprintln(a.Out, "Warning: codxs shell bypasses automatic project session synchronization; run `codxs session sync` afterward.")
	if err := cmd.Run(); err != nil {
		return a.fail(err)
	}
	return 0
}

func (a *App) runAndCode(runner *codex.Runner, home, cwd string, args []string) int {
	err := runner.Run(home, cwd, args)
	if err == nil {
		return 0
	}
	var exitErr *codex.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	return a.fail(err)
}

func splitDoubleDash(args []string) ([]string, []string) {
	for i, arg := range args {
		if arg == "--" {
			return args[:i], args[i+1:]
		}
	}
	return args, nil
}

func codexRunArgs(cwd string, child []string) []string {
	for _, arg := range child {
		if arg == "-C" || arg == "--cd" || strings.HasPrefix(arg, "--cd=") ||
			(strings.HasPrefix(arg, "-C") && len(arg) > len("-C")) {
			return append([]string(nil), child...)
		}
	}
	args := []string{"--cd", cwd}
	return append(args, child...)
}
