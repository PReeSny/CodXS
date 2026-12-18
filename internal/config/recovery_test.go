package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCrashReleasesRegistryLock(t *testing.T) {
	if os.Getenv("CODXS_TEST_LOCK_OWNER") == "1" {
		path, err := ConfigPath()
		if err != nil {
			t.Fatal(err)
		}
		unlock, err := lockConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		// Abrupt process exit deliberately bypasses the deferred unlock.
		os.Exit(23)
	}
	t.Setenv("CODXS_HOME", t.TempDir())
	child := exec.Command(os.Args[0], "-test.run=^TestCrashReleasesRegistryLock$")
	child.Env = append(os.Environ(), "CODXS_TEST_LOCK_OWNER=1")
	err := child.Run()
	if e, ok := err.(*exec.ExitError); !ok || e.ExitCode() != 23 {
		t.Fatalf("owner: %v", err)
	}
	if err := Update(func(*Config) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestDirectoryReplacementFailsClosed(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CODXS_HOME", filepath.Join(root, "manager"))
	home := filepath.Join(root, "saved")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	err := Update(func(c *Config) error { _, _, e := Reference(c, "saved", home); return e })
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(home, home+"-previous"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(); err == nil {
		t.Fatal("replacement directory selected")
	}
}
