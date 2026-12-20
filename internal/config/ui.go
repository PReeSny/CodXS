package config

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type UISettings map[string]string

func DefaultUI() UISettings {
	return UISettings{"spacing": "compact", "selection": "arrow", "alignment": "centered", "bars": "blocks", "session": "replace", "email": "masked", "theme": "Monochrome", "background": "native", "colors": "#101010 #EDEDED #AAAAAA #292929", "mouse": "on", "expand": "last", "startup": "Accounts", "refresh": "60", "time": "local", "paths": "hide", "keys": "j k h l / r q"}
}

var paletteRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}( #[0-9a-fA-F]{6}){3}$`)

// External theme files live next to ui.json. They contain only a palette.
var themeName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,48}$`)

func ThemeColors(name string) (string, bool) {
	switch name {
	case "Monochrome":
		return DefaultUI()["colors"], true
	case "Custom":
		return "", true
	}
	root, err := ManagerConfigDir()
	if err != nil || !themeName.MatchString(name) {
		return "", false
	}
	path := filepath.Join(root, "themes", name+".json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	var theme struct {
		Colors string `json:"colors"`
	}
	if err != nil || json.Unmarshal(b, &theme) != nil || !paletteRE.MatchString(theme.Colors) {
		return "", false
	}
	return theme.Colors, true
}
func Themes() []string {
	names := []string{"Monochrome", "Custom"}
	root, err := ManagerConfigDir()
	if err != nil {
		return names
	}
	files, _ := os.ReadDir(filepath.Join(root, "themes"))
	for _, f := range files {
		n, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || n == "Custom" || n == "Monochrome" {
			continue
		}
		if _, valid := ThemeColors(n); valid {
			names = append(names, n)
		}
	}
	return names
}

const ReservedUIKeys = "12aidxmeyEQRgG?"

func (s UISettings) Set(key, value string) error {
	ok := false
	switch key {
	case "spacing":
		ok = value == "compact" || value == "comfortable" || value == "spacious"
	case "selection":
		ok = value == "classic" || value == "arrow" || value == "highlight" || value == "underline"
	case "alignment":
		ok = value == "left" || value == "centered"
	case "bars":
		ok = value == "classic" || value == "smooth" || value == "blocks" || value == "text"
	case "theme":
		_, ok = ThemeColors(value)
	case "background":
		ok = value == "solid" || value == "native"
	case "colors":
		ok = paletteRE.MatchString(value)
	case "session":
		// Accept legacy ui.json and CLI values for split panes.
		if value == "right" || value == "down" {
			value = "window"
		}
		ok = value == "replace" || value == "tab" || value == "window"
	case "mouse":
		ok = value == "on" || value == "off"
	case "expand":
		ok = value == "never" || value == "last" || value == "remember" || value == "always"
	case "startup":
		ok = value == "Accounts" || value == "Profiles" || value == "Skills" || value == "MCPs" || value == "Settings"
	case "refresh":
		n, e := strconv.Atoi(value)
		ok = e == nil && (n == 0 || n >= 10 && n <= 3600)
	case "time":
		ok = value == "local" || value == "UTC"
	case "email":
		ok = value == "full" || value == "masked" || value == "hidden"
	case "paths":
		ok = value == "show" || value == "hide"
	case "keys":
		ok = s.setKeys(value, ReservedUIKeys)
	}
	if !ok {
		return errors.New("invalid interface preference")
	}
	s[key] = value
	return nil
}

func UIPath() (string, error) {
	home, err := ManagerConfigDir()
	return filepath.Join(home, "ui.json"), err
}
func LoadUI() (UISettings, error) {
	defaults := DefaultUI()
	path, err := UIPath()
	if err != nil {
		return defaults, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		// Older installations could have a registry but no saved UI settings.
		if _, statErr := os.Lstat(filepath.Join(filepath.Dir(path), "config.json")); !errors.Is(statErr, os.ErrNotExist) {
			defaults["bars"], defaults["startup"] = "classic", "Profiles"
		}
		return defaults, nil
	}
	var overrides UISettings
	if err != nil || json.Unmarshal(b, &overrides) != nil {
		return defaults, errors.New("invalid ui.json")
	}
	// Partial settings files also inherit the original defaults.
	defaults["bars"], defaults["startup"] = "classic", "Profiles"
	if overrides["startup"] == "Usage" {
		overrides["startup"] = "Profiles"
	}
	for k, v := range overrides {
		// Keep previously valid bindings readable. New edits reserve E and Q.
		if k == "keys" && strings.ContainsAny(v, "EQ") {
			if defaults.setKeys(v, "1234aindxmeyosDRgG?u") {
				continue
			}
		}
		if err := defaults.Set(k, v); err != nil {
			return DefaultUI(), err
		}
	}
	return defaults, nil
}

func UpdateUI(key, value string, preview bool) (UISettings, error) {
	path, err := UIPath()
	if err != nil {
		return nil, err
	}
	unlock, err := lockConfig(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := LoadUI()
	if key == "reset" {
		s = DefaultUI()
	} else {
		if err != nil {
			return nil, err
		}
		if err = s.Set(key, value); err != nil {
			return nil, err
		}
	}
	if preview {
		return s, nil
	}
	return writeUI(path, s)
}

// Seed only the changed preferences when saving a new registry for the first
// time. Never replace settings already saved before adding the first account.
func seedUI(registry string) error {
	if _, err := os.Lstat(registry); !errors.Is(err, os.ErrNotExist) {
		return nil
	}
	path := filepath.Join(filepath.Dir(registry), "ui.json")
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	defaults := DefaultUI()
	_, err = writeUI(path, UISettings{"bars": defaults["bars"], "startup": defaults["startup"]})
	return err
}

func writeUI(path string, s UISettings) (UISettings, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".ui-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return s, os.Rename(f.Name(), path)
}

func (s UISettings) setKeys(value, reserved string) bool {
	keys := strings.Fields(value)
	if len(keys) != 7 {
		return false
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if len(k) != 1 || !unicode.IsPrint(rune(k[0])) || strings.Contains(reserved, k) || seen[k] {
			return false
		}
		seen[k] = true
	}
	s["keys"] = value
	return true
}
