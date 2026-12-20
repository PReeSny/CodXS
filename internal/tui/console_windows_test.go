package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A separate console receives only the synthetic registration and its cwd.
func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == "open" && os.Args[2] == "--id" && os.Args[3] == "window-fixture" && os.Getenv("CODXS_TEST_NEW_CONSOLE") == "1" {
		cwd, e := os.Getwd()
		if e != nil || cwd != os.Getenv("CODXS_TEST_WINDOW_DIR") {
			os.Exit(2)
		}
		if os.WriteFile("window-result", []byte("ok"), 0600) != nil {
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestIsolatedWindow(t *testing.T) {
	if os.Getenv("CODXS_TEST_NEW_CONSOLE") != "1" {
		t.Skip("dedicated Windows lab")
	}
	dir := filepath.Join(t.TempDir(), "Projeto São Paulo")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODXS_TEST_WINDOW_DIR", dir)
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	if e = systemWindow(exe, dir, "window-fixture"); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		if b, e := os.ReadFile(filepath.Join(dir, "window-result")); e == nil && string(b) == "ok" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("window did not acknowledge cwd and registration")
}
