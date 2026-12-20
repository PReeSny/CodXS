package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PReeSny/codxs/internal/config"
)

func junction(t *testing.T, link, target string) {
	t.Helper()
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; New-Item -Type Junction -Path $env:TEST_LINK -Target $env:TEST_TARGET")
	cmd.Env = append(os.Environ(), "TEST_LINK="+link, "TEST_TARGET="+target)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Cleanup(func() {
		if err := os.Remove(link); err != nil {
			t.Error(err)
		}
	})
}

func TestJunctionProject(t *testing.T) {
	base, err := config.NativePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, alias, chain := filepath.Join(base, "João Studio"), filepath.Join(base, "alias"), filepath.Join(base, "chain")
	sub := filepath.Join(real, "sub")
	mustMkdir(t, sub)
	junction(t, alias, real)
	junction(t, chain, alias)
	child := filepath.Join(chain, "sub")
	info, err := os.Lstat(alias)
	if err != nil {
		t.Fatal(err)
	}
	_, evalErr := filepath.EvalSymlinks(child)
	t.Logf("junction mode %s, EvalSymlinks(child) = %v", info.Mode(), evalErr)
	profile := filepath.Join(base, "profile")
	writeProfileSession(t, profile, chain, testSessionA, time.Now(), false, false, "portable")
	init, err := Init(InitOptions{ProjectRoot: real, ManagerHome: filepath.Join(base, "manager"), ProfileHome: profile, ImportExisting: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{real, alias, chain, child} {
		root, p, err := FindProject(path)
		if err != nil || p.ProjectID != init.Project.ProjectID || !strings.EqualFold(root, real) {
			t.Errorf("find %s: %q %v", path, root, err)
		}
	}
	other := filepath.Join(base, "other")
	copyProjectMirror(t, real, other)
	result, err := Sync(Options{ProjectRoot: other, ProfileHome: filepath.Join(base, "second"), ManagerHome: filepath.Join(base, "manager2")})
	if err != nil || result.Imported != 1 {
		t.Errorf("session via junction: %+v %v", result, err)
	}
	t.Setenv("CODXS_CATALOG_HOME", filepath.Join(base, "catalog"))
	t.Setenv("CODEX_HOME", child)
	cfg := config.New()
	p, added, err := config.Reference(cfg, "fixture", os.Getenv("CODEX_HOME"))
	if err != nil || !added || !p.External || !strings.EqualFold(p.CodexHome, sub) {
		t.Errorf("reference %+v %v", p, err)
	}
	if _, _, err := config.Reference(cfg, "duplicate", sub); err == nil {
		t.Error("duplicate physical directory accepted")
	}
	cfg.Bindings[real] = "fixture"
	if n, _, ok := config.ResolveProfile(cfg, filepath.Join(child, "future")); !ok || n != "fixture" {
		t.Error("binding lost")
	}
}

func TestJunctionIsolation(t *testing.T) {
	base, err := config.NativePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, out := filepath.Join(base, "root"), filepath.Join(base, "out")
	mustMkdir(t, root)
	mustMkdir(t, out)
	junction(t, filepath.Join(root, "escape"), out)
	meta := map[string]any{"type": "session_meta", "payload": map[string]any{"cwd": "original"}}
	if rewriteCWD(meta, root, "escape/new", false) {
		t.Error("restored cwd outside checkout")
	}
	junction(t, filepath.Join(root, ".codxs"), out)
	if _, _, err := FindProject(root); err == nil || err == ErrNotInitialized {
		t.Error("accepted redirected metadata")
	}
	junction(t, filepath.Join(root, "loop"), root)
	missing := filepath.Join(base, "removed")
	mustMkdir(t, missing)
	junction(t, filepath.Join(root, "broken"), missing)
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"escape", "escape/new", "broken", "broken/new", strings.Repeat("loop/", 70) + "loop"} {
		path := filepath.Join(root, rel)
		if _, ok := relativeWithin(root, path); ok {
			t.Errorf("unsafe cwd %s", rel)
		}
		if strings.HasPrefix(rel, "broken") || strings.HasPrefix(rel, "loop") {
			if _, err := normalizeExistingDir(path); err == nil {
				t.Errorf("invalid project %s", rel)
			}
		}
	}
}
