package codex

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/gofrs/flock"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Runner struct {
	Observe    func(int) func(bool)
	Executable string
}

type CredentialStores struct {
	CLI      string `toml:"cli_auth_credentials_store"`
	MCPOAuth string `toml:"mcp_oauth_credentials_store"`
}

func Find() (*Runner, error) {
	if override := strings.TrimSpace(os.Getenv("CODXS_CODEX_BIN")); override != "" {
		if override == NativeUnavailable {
			return nil, Missing
		}
		if override == PortableUnconfigured {
			return nil, Unconfigured
		}
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(override), "codex.exe") {
			if err := checkNative(override); err != nil {
				return nil, err
			}
		}
		path, err := exec.LookPath(override)
		if err != nil {
			return nil, Missing
		}
		return nativeRunner(path)
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		return nil, Missing
	}
	return nativeRunner(path)
}

func nativeRunner(path string) (*Runner, error) {
	if runtime.GOOS == "linux" {
		resolved, e := filepath.EvalSymlinks(path)
		if e != nil {
			return nil, e
		}
		parts := strings.Split(resolved, "/")
		if (len(parts) > 2 && parts[1] == "mnt" && len(parts[2]) == 1) || strings.HasSuffix(strings.ToLower(resolved), ".exe") {
			return nil, errors.New("set CODXS_CODEX_BIN to native Linux Codex")
		}
	}
	return &Runner{Executable: path}, nil
}

func (r *Runner) Run(codexHome, cwd string, args []string) error {
	return r.RunWithEnv(codexHome, cwd, args, nil)
}

func (r *Runner) RunWithEnv(codexHome, cwd string, args []string, extraEnv map[string]string) error {
	cmd := exec.Command(r.Executable, args...)
	cmd.Env = EnvWithCodexHome(os.Environ(), codexHome)
	for key, value := range extraEnv {
		cmd.Env = setEnv(cmd.Env, key, value)
	}
	if cwd != "" {
		cmd.Dir = cwd
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	interrupts := make(chan os.Signal, 2)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	if err := cmd.Start(); err != nil {
		return err
	}
	if r.Observe != nil {
		finish := r.Observe(cmd.Process.Pid)
		defer func() { finish(cmd.ProcessState != nil && cmd.ProcessState.Success()) }()
	}
	waited := make(chan error, 1)
	go func() {
		waited <- cmd.Wait()
	}()
	var err error
	for err == nil {
		select {
		case err = <-waited:
			if err == nil {
				return nil
			}
		case <-interrupts:
			// Codex receives terminal interrupts from the same foreground process
			// group. Keep CodXS alive long enough to wait and run post-sync, but
			// do not forward a duplicate interrupt to the child.
		}
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return &ExitError{Code: normalizedExitCode(exitErr), Err: err}
		}
		return err
	}
	return nil
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(env)+1)
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			continue
		}
		result = append(result, item)
	}
	return append(result, prefix+value)
}

func (r *Runner) Capture(codexHome, cwd string, args []string) (string, int, error) {
	cmd := exec.Command(r.Executable, args...)
	cmd.Env = EnvWithCodexHome(os.Environ(), codexHome)
	if cwd != "" {
		cmd.Dir = cwd
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err == nil {
		return strings.TrimSpace(out.String()), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return strings.TrimSpace(out.String()), normalizedExitCode(exitErr), nil
	}
	return strings.TrimSpace(out.String()), -1, err
}

func EnvWithCodexHome(env []string, codexHome string) []string {
	key := "CODEX_HOME"
	prefix := key + "="
	out := make([]string, 0, len(env)+2)
	for _, item := range env {
		k, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(k) {
		case "CODXS_ACTIVE_HOME", "CODXS_APP_SERVER_TOKEN", "CODXS_MANAGED_REMOTE", "OPENAI_API_KEY", "CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "CODEX_AUTH_JSON", "OPENAI_BASE_URL", "CODEX_APP_SERVER_URL", "CODEX_REMOTE":
			continue
		}
		match := strings.HasPrefix(item, prefix)
		if runtime.GOOS == "windows" {
			match = strings.EqualFold(strings.SplitN(item, "=", 2)[0], key)
		}
		if !match {
			out = append(out, item)
		}
	}
	out = append(out, prefix+codexHome)
	out = append(out, "CODXS_ACTIVE_HOME="+codexHome)
	return out
}

func EnsureProfileHome(home, credentialStore string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(home, 0o700)
	}
	configPath := filepath.Join(home, "config.toml")
	return updateStores(configPath, credentialStore, false)
}

// EnsureMCPOAuthCredentialStore migrates profiles created by older codxs
// versions. It adds the MCP OAuth store only when it is absent and follows the
// existing CLI credential-store choice, preserving explicit MCP overrides.
func EnsureMCPOAuthCredentialStore(home string) error {
	path := filepath.Join(home, "config.toml")
	return updateStores(path, "", true)
}

func ReadCredentialStores(path string) (CredentialStores, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CredentialStores{}, err
	}
	var stores CredentialStores
	if err := toml.Unmarshal(data, &stores); err != nil {
		return CredentialStores{}, fmt.Errorf("invalid TOML %s: %w", path, err)
	}
	return stores, nil
}

func updateStores(path, store string, migrate bool) error {
	lock := flock.New(path + ".codxs.lock")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	locked, err := lock.TryLockContext(ctx, 25*time.Millisecond)
	if err != nil {
		return err
	}
	if !locked {
		return errors.New("configuration busy")
	}
	defer lock.Unlock()
	data, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && (!missing || migrate) {
		return err
	}
	if migrate {
		var current CredentialStores
		if err := toml.Unmarshal(data, &current); err != nil {
			return err
		}
		if current.MCPOAuth != "" {
			return nil
		}
		store = current.CLI
	}

	if store == "" {
		store = "file"
	}
	switch store {
	case "file", "auto", "keyring":
	default:
		return fmt.Errorf("unsupported credential store %q", store)
	}
	settings := map[string]string{
		"cli_auth_credentials_store":  fmt.Sprintf("cli_auth_credentials_store = %q", store),
		"mcp_oauth_credentials_store": fmt.Sprintf("mcp_oauth_credentials_store = %q", store),
	}
	if missing {
		content := "# Managed by CodXS. You may add other Codex settings below.\n" +
			settings["cli_auth_credentials_store"] + "\n" +
			settings["mcp_oauth_credentials_store"] + "\n"
		return replaceStores(path, nil, content, store)
	}
	var existing CredentialStores
	if err := toml.Unmarshal(data, &existing); err != nil {
		return fmt.Errorf("invalid TOML %s: %w", path, err)
	}
	lines := strings.Split(string(data), "\n")
	inTopLevel := true
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "[") {
			inTopLevel = false
		}
		if !inTopLevel {
			continue
		}
		for key, line := range settings {
			if isAssignment(trimmed, key) {
				lines[i] = line
				delete(settings, key)
				break
			}
		}
	}
	if len(settings) > 0 {
		insertAt := 0
		for insertAt < len(lines) {
			trimmed := strings.TrimSpace(lines[insertAt])
			if strings.HasPrefix(trimmed, "[") {
				break
			}
			insertAt++
		}
		updated := make([]string, 0, len(lines)+len(settings))
		updated = append(updated, lines[:insertAt]...)
		if line, ok := settings["cli_auth_credentials_store"]; ok {
			updated = append(updated, line)
		}
		if line, ok := settings["mcp_oauth_credentials_store"]; ok {
			updated = append(updated, line)
		}
		updated = append(updated, lines[insertAt:]...)
		lines = updated
	}
	content := strings.Join(lines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return replaceStores(path, data, content, store)
}

func replaceStores(path string, original []byte, content, store string) error {
	before, after := map[string]any{}, map[string]any{}
	if toml.Unmarshal(original, &before) != nil || toml.Unmarshal([]byte(content), &after) != nil {
		return errors.New("invalid credential configuration")
	}
	before["cli_auth_credentials_store"] = store
	before["mcp_oauth_credentials_store"] = store
	if !reflect.DeepEqual(before, after) {
		return errors.New("credential update would change unrelated settings")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".credentials-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.WriteString(content); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	current, err := os.ReadFile(path)
	if original == nil {
		if !errors.Is(err, os.ErrNotExist) {
			return errors.New("configuration appeared during update")
		}
	} else if err != nil || !bytes.Equal(current, original) {
		return errors.New("configuration changed during update")
	}
	return os.Rename(tmp.Name(), path)
}

func isAssignment(line, key string) bool {
	lhs, _, ok := strings.Cut(line, "=")
	if !ok {
		return false
	}
	lhs = strings.TrimSpace(lhs)
	return lhs == key || lhs == `"`+key+`"` || lhs == `'`+key+`'`
}

type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }
