package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/PReeSny/codxs/internal/pathutil"
	"github.com/gofrs/flock"
)

const CurrentVersion = 3

const configLockTimeout = 45 * time.Second

type Profile struct {
	DisplayName string `json:"display_name,omitempty"`
	Group       string `json:"group,omitempty"`
	StartDir    string `json:"start_dir,omitempty"`

	Preferences
	ID       string `json:"id"`
	External bool   `json:"external,omitempty"`
	Identity string `json:"directory_id,omitempty"`

	CodexHome          string   `json:"codex_home"`
	Description        string   `json:"description,omitempty"`
	CreatedAt          string   `json:"created_at"`
	ExcludedMCPServers []string `json:"excluded_mcp_servers,omitempty"`
}

// RC.2 rewrites known fields only. Keep a source-bound copy of the
// instruction preferences in its publication map. Resource keys always
// begin with mcp/ or skills/. Never recover an approval from this record.
const instructionPolicyKey = "instructions/v1"

type instructionPolicy struct {
	Source                            string
	Enabled, History, Review, Managed bool
}

type Sharing struct {
	// Older source policies were enabled implicitly. Keep a disabled policy
	// non-nil so pausing distribution cannot turn legacy inheritance back on.
	Disabled bool `json:"disabled,omitempty"`
	// External recipients are opt-in, by immutable registration ID.
	Recipients map[string]bool `json:"recipients,omitempty"`
	// Managed destinations default to included. External consent is separate.
	Excluded                    map[string]bool `json:"excluded,omitempty"`
	SourceID                    string
	MCP, Skills, Auto, Approved bool
	Instructions                bool `json:"instructions"`
	FirstManaged                bool
	ManagedAuto                 bool
	ReviewInstructions          bool
	InstructionHistory          bool `json:"instruction_history,omitempty"`
	Status, Last                string
	Published                   map[string]string
}

// Registration IDs are opaque. Never interpret an unknown ID as a name or a default.
func (c *Config) NameByID(id string) (string, error) {
	if id == "" {
		return "", errors.New("workspace ID is required")
	}
	found := ""
	for name, pr := range c.Profiles {
		if pr.ID != id {
			continue
		}
		if found != "" {
			return "", errors.New("ambiguous workspace ID")
		}
		found = name
	}
	if found == "" {
		return "", errors.New("unknown workspace ID")
	}
	return found, nil
}

func (c *Config) SharingSource() string {
	if c.Sharing != nil && c.Sharing.SourceID != "" {
		name, _ := c.NameByID(c.Sharing.SourceID)
		return name
	}
	return ""
}

// AccountOpening stores opaque registration/workspace references for the TUI.
type AccountOpening struct {
	Started   int64  `json:"started,omitempty"`
	Mode      string `json:"mode,omitempty"`
	Preferred string `json:"preferred,omitempty"`
	Last      string `json:"last,omitempty"`
}

type Config struct {
	Unavailable   []string        `json:"-"` // Names omitted from a read-only view.
	SkipSetup     bool            `json:"skip_setup,omitempty"`
	Expanded      map[string]bool `json:"expanded,omitempty"`
	LastWorkspace string          `json:"last_workspace,omitempty"`
	LastStarted   int64           `json:"last_started,omitempty"`

	AccountNames    map[string]string         `json:"account_names,omitempty"`
	AccountOpenings map[string]AccountOpening `json:"account_openings,omitempty"`
	Sharing         *Sharing                  `json:"sharing,omitempty"`
	Version         int                       `json:"version"`
	DefaultProfile  string                    `json:"default_profile,omitempty"`
	Profiles        map[string]Profile        `json:"profiles"`
	Bindings        map[string]string         `json:"bindings"`
}

func New() *Config {
	return &Config{
		Version:  CurrentVersion,
		Profiles: map[string]Profile{},
		Bindings: map[string]string{},
	}
}

// DataRoot returns the CodXS store for a given installation method.
func DataRoot(base string, suffix ...string) string {
	return filepath.Join(append([]string{base, "codxs"}, suffix...)...)
}

func ManagerConfigDir() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("CODXS_HOME")); custom != "" {
		return filepath.Abs(expandHome(custom))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return DataRoot(appData), nil
		}
		return DataRoot(filepath.Join(home, "AppData", "Roaming")), nil
	case "darwin":
		return DataRoot(filepath.Join(home, "Library", "Application Support")), nil
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return DataRoot(xdg), nil
		}
		return DataRoot(filepath.Join(home, ".config")), nil
	}
}

func ProfilesDataDir() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("CODXS_PROFILES_HOME")); custom != "" {
		return filepath.Abs(expandHome(custom))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return DataRoot(local, "profiles"), nil
		}
		return DataRoot(filepath.Join(home, "AppData", "Local"), "profiles"), nil
	case "darwin":
		return DataRoot(filepath.Join(home, "Library", "Application Support"), "profiles"), nil
	default:
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			return DataRoot(xdg, "profiles"), nil
		}
		return DataRoot(filepath.Join(home, ".local", "share"), "profiles"), nil
	}
}

func ConfigPath() (string, error) {
	dir, err := ManagerConfigDir()
	if err != nil {
		return "", err
	}
	dir, err = NativePath(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func SharedCodexHome() (string, error) {
	if root := os.Getenv("CODXS_CATALOG_HOME"); root != "" {
		dir, e := NativePath(root)
		if e != nil {
			return "", e
		}
		if _, err := os.Lstat(filepath.Join(dir, "auth.json")); !os.IsNotExist(err) {
			return "", errors.New("catalog cannot be an authentication home")
		}
		if active := os.Getenv("CODEX_HOME"); active != "" {
			if home, err := NativePath(active); err == nil && strings.EqualFold(dir, home) {
				return "", errors.New("catalog cannot be an active home")
			}
		}
		return dir, nil
	}
	dir, err := ManagerConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "shared"), nil
}

func SharedMCPConfigPath() (string, error) {
	home, err := SharedCodexHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "config.toml"), nil
}

func Load() (*Config, error) { return loadRegistry(nil) }

// LoadAvailable is a read-only launch view. A disconnected sharing peer
// must neither become a launch target nor prevent opening a healthy home.
func LoadAvailable() (*Config, error) { return loadRegistry(map[string]Profile{}) }
func loadRegistry(unavailable map[string]Profile) (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	unlock, err := lockConfigShared(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	cfg, e := readRegistry(path, unavailable)
	if e == nil && len(unavailable) > 0 {
		for n := range unavailable {
			cfg.Unavailable = append(cfg.Unavailable, n)
		}
		sort.Strings(cfg.Unavailable)
		if len(cfg.Profiles) == 0 {
			cfg.SkipSetup = true
		}
	}
	return cfg, e
}

func readRegistry(path string, unavailable map[string]Profile) (*Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := New()
		c.Sharing = &Sharing{FirstManaged: true, ManagedAuto: true, MCP: true, Skills: true, Instructions: true, Auto: true}
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	cfg := New()
	if err := json.Unmarshal(b, cfg); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	if cfg.Sharing != nil {
		var old struct{ Sharing struct{ Instructions *bool } }
		if err := json.Unmarshal(b, &old); err != nil {
			return nil, err
		}
		if old.Sharing.Instructions == nil {
			cfg.Sharing.Instructions = true
			cfg.Sharing.ReviewInstructions = true
			s := cfg.Sharing
			var saved instructionPolicy
			if json.Unmarshal([]byte(s.Published[instructionPolicyKey]), &saved) == nil && saved.Source != "" && saved.Source == s.SourceID {
				s.Instructions, s.InstructionHistory, s.ReviewInstructions = saved.Enabled, saved.History, saved.Review
				s.ManagedAuto = saved.Managed
			}
		}
		delete(cfg.Sharing.Published, instructionPolicyKey)
	}
	if cfg.Version == 0 {
		cfg.Version = CurrentVersion
	}
	if cfg.Version > CurrentVersion {
		return nil, fmt.Errorf("config version %d is newer than supported version %d", cfg.Version, CurrentVersion)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]Profile{}
	}
	if cfg.Bindings == nil {
		cfg.Bindings = map[string]string{}
	}
	for name, p := range cfg.Profiles {
		if err := p.Preferences.Validate(); err != nil {
			return nil, err
		}
		if p.ID == "" {
			return nil, errors.New("unidentified legacy registry: use a new CODXS_HOME and explicit imports")
		}
		if err := ValidateProfileName(name); err != nil {
			return nil, fmt.Errorf("invalid profile in config: %w", err)
		}
	}
	if err := validateHomes(cfg, unavailable, true); err != nil {
		return nil, err
	}
	for n := range unavailable {
		delete(cfg.Profiles, n)
	}
	return cfg, nil
}

func Save(cfg *Config) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()
	return savePath(path, cfg)
}

// Update serializes a complete load-modify-save transaction across CodXS
// processes. Callers should use Update instead of a separate Load and Save
// whenever they mutate configuration, otherwise concurrent commands can lose
// each other's changes even when each individual rename is atomic.
func Update(mutate func(*Config) error) error { return Transaction(false, mutate) }
func Transaction(preview bool, mutate func(*Config) error) error {
	return transaction(preview, nil, false, mutate)
}

// SharingTransaction isolates offline registrations during planning. Only
// sharing preferences can change. Restore all registrations before saving.
func SharingTransaction(preview bool, mutate func(*Config, map[string]Profile) error) error {
	offline := map[string]Profile{}
	return transaction(preview, offline, true, func(c *Config) error { return mutate(c, offline) })
}

// WorkspaceTransaction can select or edit available workspaces, never register
// or remove one. The original offline entries are restored under the same lock.
func WorkspaceTransaction(preview bool, mutate func(*Config) error) error {
	return transaction(preview, map[string]Profile{}, false, mutate)
}

func transaction(preview bool, offline map[string]Profile, sharingOnly bool, mutate func(*Config) error) error {
	if mutate == nil {
		return errors.New("config update function is required")
	}
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()
	cfg, err := readRegistry(path, offline)
	if err != nil {
		return err
	}
	var before []byte
	if sharingOnly {
		before, _ = json.Marshal(cfg.Sharing)
	}
	if err := mutate(cfg); err != nil {
		return err
	}
	if preview {
		return nil
	}
	if sharingOnly {
		after, _ := json.Marshal(cfg.Sharing)
		if string(before) == string(after) {
			return nil
		}
	}
	for n, p := range offline {
		cfg.Profiles[n] = p
	}
	return writeRegistry(path, cfg, offline)
}

func lockConfig(path string) (func(), error) {
	return lockConfigMode(path, false)
}

func lockConfigShared(path string) (func(), error) {
	return lockConfigMode(path, true)
}

func lockConfigMode(path string, shared bool) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	lock := flock.New(path + ".lock")
	ctx, cancel := context.WithTimeout(context.Background(), configLockTimeout)
	var locked bool
	var err error
	if shared {
		locked, err = lock.TryRLockContext(ctx, 25*time.Millisecond)
	} else {
		locked, err = lock.TryLockContext(ctx, 25*time.Millisecond)
	}
	cancel()
	if err != nil {
		return nil, fmt.Errorf("lock config: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("lock config: timed out after %s", configLockTimeout)
	}
	return func() { _ = lock.Unlock() }, nil
}

func savePath(path string, cfg *Config) error { return writeRegistry(path, cfg, nil) }
func writeRegistry(path string, cfg *Config, offline map[string]Profile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if len(cfg.Unavailable) > 0 {
		return errors.New("cannot save an incomplete registry")
	}
	if err := validateHomes(cfg, offline, false); err != nil {
		return err
	}
	cfg.Version = CurrentVersion
	disk := *cfg
	if s := cfg.Sharing; s != nil && s.SourceID != "" {
		copyPolicy := *s
		copyPolicy.Published = map[string]string{}
		maps.Copy(copyPolicy.Published, s.Published)
		saved, _ := json.Marshal(instructionPolicy{s.SourceID, s.Instructions, s.InstructionHistory, s.ReviewInstructions, s.ManagedAuto})
		copyPolicy.Published[instructionPolicyKey] = string(saved)
		disk.Sharing = &copyPolicy
	}
	b, err := json.MarshalIndent(&disk, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config.json.tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o600); err != nil {
			return err
		}
	}
	if _, err := tmp.Write(b); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := seedUI(path); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func ValidateProfileName(name string) error {
	if name == "" {
		return errors.New("profile name cannot be empty")
	}
	if strings.HasPrefix(name, "-") || strings.HasSuffix(name, ".") || !filepath.IsLocal(name) {
		return fmt.Errorf("invalid profile name %q: dot path segments are not allowed", name)
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if !ok {
			return fmt.Errorf("invalid profile name %q: use letters, numbers, dot, dash or underscore", name)
		}
	}
	return nil
}

func DefaultProfileHome(name string) (string, error) {
	if err := ValidateProfileName(name); err != nil {
		return "", err
	}
	base, err := ProfilesDataDir()
	if err != nil {
		return "", err
	}
	home := filepath.Join(base, name)
	rel, err := filepath.Rel(base, home)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("profile home for %q escapes profiles directory", name)
	}
	return home, nil
}

func NormalizePath(path string) (string, error) {
	if path == "" {
		return "", errors.New("path cannot be empty")
	}
	path = expandHome(path)
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	abs, err = pathutil.Optional(abs)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
	}
	return abs, nil
}

func ResolveProfile(cfg *Config, path string) (string, string, bool) {
	normalized, err := NormalizePath(path)
	if err != nil {
		return "", "", false
	}
	type candidate struct {
		root    string
		profile string
	}
	var candidates []candidate
	for root, profile := range cfg.Bindings {
		normalizedRoot, err := NormalizePath(root)
		if err != nil {
			continue
		}
		if normalized == normalizedRoot || isWithin(normalized, normalizedRoot) {
			candidates = append(candidates, candidate{root: normalizedRoot, profile: profile})
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return len(candidates[i].root) > len(candidates[j].root) })
	if len(candidates) > 0 {
		return candidates[0].profile, candidates[0].root, true
	}
	if cfg.DefaultProfile != "" {
		if _, ok := cfg.Profiles[cfg.DefaultProfile]; ok {
			return cfg.DefaultProfile, "default", true
		}
	}
	return "", "", false
}

func NewProfile(home, description string) Profile {
	var b [16]byte
	rand.Read(b[:])
	return Profile{ID: hex.EncodeToString(b[:]),
		CodexHome:   home,
		Description: strings.TrimSpace(description),
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
}

func RemoveBindingsForProfile(cfg *Config, name string) {
	for path, profile := range cfg.Bindings {
		if profile == name {
			delete(cfg.Bindings, path)
		}
	}
}

func SortedProfileNames(cfg *Config) []string {
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func SetMCPExcluded(profile Profile, server string, excluded bool) Profile {
	set := make(map[string]bool, len(profile.ExcludedMCPServers)+1)
	for _, name := range profile.ExcludedMCPServers {
		if name != "" {
			set[name] = true
		}
	}
	if excluded {
		set[server] = true
	} else {
		delete(set, server)
	}
	profile.ExcludedMCPServers = profile.ExcludedMCPServers[:0]
	for name := range set {
		profile.ExcludedMCPServers = append(profile.ExcludedMCPServers, name)
	}
	sort.Strings(profile.ExcludedMCPServers)
	return profile
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func isWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
