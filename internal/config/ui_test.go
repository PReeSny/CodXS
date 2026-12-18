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
