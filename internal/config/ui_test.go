package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExternalTheme(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CODXS_HOME", root)
	dir := filepath.Join(root, "themes")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Paper.json"), []byte(`{"colors":"#FFFFFF #141414 #404040 #CCCCCC"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateUI("theme", "Paper", false); err != nil {
		t.Fatal(err)
	}
	if len(Themes()) != 3 {
		t.Fatal(Themes())
	}
	if _, ok := ThemeColors("../Paper"); ok {
		t.Fatal("unsafe path")
	}
}

func TestUISettings(t *testing.T) {
	t.Setenv("CODXS_HOME", t.TempDir())
	if _, err := UpdateUI("theme", "Custom", true); err != nil {
		t.Fatal(err)
	}
	if s, _ := LoadUI(); s["theme"] != "Monochrome" {
		t.Fatal(s)
	}
	if _, err := UpdateUI("refresh", "120", false); err != nil {
		t.Fatal(err)
	}
	if s, _ := LoadUI(); s["refresh"] != "120" {
		t.Fatal(s)
	}
	for k, v := range map[string]string{"keys": "x x x x x x x", "refresh": "1", "theme": "\x1b", "colors": "bad"} {
		if _, err := UpdateUI(k, v, false); err == nil {
			t.Fatal(k)
		}
	}
}

func TestUIInstallationDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, ui, bars, startup string
		existing                bool
	}{
		{"new", "", "blocks", "Accounts", false},
		{"existing registry", "", "classic", "Profiles", true},
		{"partial", `{"refresh":"120"}`, "classic", "Profiles", true},
		{"custom", `{"bars":"smooth","startup":"Settings","paths":"show","selection":"underline"}`, "smooth", "Settings", true},
		{"before first account", `{"bars":"classic","startup":"Profiles"}`, "classic", "Profiles", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("CODXS_HOME", root)
			ui := filepath.Join(root, "ui.json")
			if tc.existing {
				if err := os.WriteFile(filepath.Join(root, "config.json"), []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.ui != "" {
				if err := os.WriteFile(ui, []byte(tc.ui), 0600); err != nil {
					t.Fatal(err)
				}
			}
			check := func() {
				t.Helper()
				s, err := LoadUI()
				if err != nil || s["bars"] != tc.bars || s["startup"] != tc.startup {
					t.Fatal(s, err)
				}
			}
			check()
			if err := Transaction(true, func(*Config) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if tc.ui == "" {
				if _, err := os.Stat(ui); !os.IsNotExist(err) {
					t.Fatal("preview created ui.json")
				}
			}
			if err := Save(New()); err != nil {
				t.Fatal(err)
			}
			check()
			if tc.existing || tc.ui != "" {
				b, err := os.ReadFile(ui)
				if string(b) != tc.ui || (tc.ui == "" && !os.IsNotExist(err)) {
					t.Fatal("existing preferences changed", string(b), err)
				}
			}
		})
	}
}
