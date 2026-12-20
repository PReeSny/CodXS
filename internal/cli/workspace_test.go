package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

// Windows can give t.TempDir an 8.3 prefix while CodXS resolves the long
// name. Require absolute paths to the same existing directory in either form.
func sameTestDir(got, want string) bool {
	if !filepath.IsAbs(got) || !filepath.IsAbs(want) {
		return false
	}
	a, err := os.Stat(got)
	if err != nil || !a.IsDir() {
		return false
	}
	b, err := os.Stat(want)
	return err == nil && b.IsDir() && os.SameFile(a, b)
}

func TestSameTestDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "João Studio")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || !sameTestDir(resolved, dir) {
		t.Fatalf("resolved directory %q differs from %q: %v", resolved, dir, err)
	}
	file := filepath.Join(dir, "marker")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing")
	if sameTestDir(root, dir) || sameTestDir(file, file) || sameTestDir(missing, missing) || sameTestDir(".", ".") {
		t.Fatal("accepted distinct directories, a file, a missing path or a relative path")
	}
}

// Reuse the test executable as an isolated direct Codex stand-in.
func TestMain(m *testing.M) {
	if reply := os.Getenv("CODXS_TEST_LIMITS_RPC"); reply != "" {
		serveLimitsFixture(reply)
		return
	}
	if home := os.Getenv("CODXS_TEST_LAUNCH_HOME"); home != "" {
		cwd, _ := os.Getwd()
		if expected := os.Getenv("CODXS_TEST_CWD"); expected != "" && !sameTestDir(cwd, expected) {
			os.Exit(4)
		}
		got := os.Getenv("CODEX_HOME")
		if !sameTestDir(got, home) || os.Getenv("CODXS_ACTIVE_HOME") != got || !slices.Equal(os.Args[1:], []string{"--model", "fixture", "--no-daemon"}) {
			os.Exit(3)
		}
		os.Exit(0)
	}
	// Never inherit the installed catalog when testing temporary registries.
	if err := os.Unsetenv("CODXS_CATALOG_HOME"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
func TestWorkspaceLaunch(t *testing.T) {
	root := setupCodXS(t)
	t.Chdir(root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_CODEX_BIN", exe)
	t.Setenv("CODEX_HOME", t.TempDir())
	invokeCodXS(t, 0, "add", "unselected")
	profile := invokeCodXS(t, 0, "add", "chosen")
	invokeCodXS(t, 0, "model", "chosen", "fixture")
	dir := t.TempDir()
	invokeCodXS(t, 0, "workspace", "label", "chosen", "My account")
	if invokeCodXS(t, 0, "workspace", "select", "chosen")["display_name"] != "My account" {
		t.Fatal("label")
	}
	invokeCodXS(t, 0, "workspace", "label", "chosen", "--clear")
	invokeCodXS(t, 0, "workspace", "group", "chosen", "Team")
	invokeCodXS(t, 0, "workspace", "group", "unselected", "Team")
	invokeCodXS(t, 0, "workspace", "start-dir", "chosen", dir)
	invokeCodXS(t, 1, "workspace", "select", "chosen", "wrong")
	invokeCodXS(t, 0, "workspace", "select", "chosen", profile["id"].(string))
	t.Setenv("CODXS_TEST_CWD", root)
	t.Setenv("CODXS_TEST_LAUNCH_HOME", profile["home"].(string))
	a := New("test")
	if a.launch("unselected", profile["id"].(string), config.Preferences{Model: "fixture"}, true) == nil {
		t.Fatal("changed workspace")
	}
	if err := a.launch("chosen", profile["id"].(string), config.Preferences{Model: "fixture"}, true); err != nil {
		t.Fatal(err)
	}
	if a.open([]string{"--id", profile["id"].(string)}) != 0 {
		t.Fatal("new window lost current working directory")
	}
	t.Setenv("CODXS_TEST_CWD", dir)
	if a.open([]string{"chosen"}) != 0 {
		t.Fatal("named launch lost configured start directory")
	}
	invokeCodXS(t, 0, "yolo", "chosen", "on", "--confirm")
	if a.launch("chosen", profile["id"].(string), config.Preferences{Model: "fixture"}, true) == nil {
		t.Fatal("permission change ignored")
	}
}
func TestWorkspaceOperations(t *testing.T) {
	setupCodXS(t)
	a := New("test")
	invokeCodXS(t, 0, "--dry-run", "settings", "theme", "Custom")
	if invokeCodXS(t, 0, "settings")["theme"] != "Monochrome" {
		t.Fatal("preview wrote")
	}
	invokeCodXS(t, 0, "settings", "background", "solid")
	if s, e := config.LoadUI(); e != nil || s["background"] != "solid" {
		t.Fatal(s, e)
	}
	if invokeCodXS(t, 0, "settings", "reset")["background"] != "native" {
		t.Fatal("reset should restore native background")
	}
	home := t.TempDir()
	path := filepath.Join(home, "config.toml")
	contents := []byte("# untouched\r\nmodel='fixture'\r\n")
	if e := os.WriteFile(path, contents, 0600); e != nil {
		t.Fatal(e)
	}
	invokeCodXS(t, 0, "import", "--home", home, "ext")
	invokeCodXS(t, 0, "add", "one")
	invokeCodXS(t, 0, "add", "two")
	invokeCodXS(t, 0, "--dry-run", "catalog", "create", "docs", "https://example.org")
	if len(invokeCodXS(t, 0, "mcp", "list")["servers"].([]any)) != 0 {
		t.Fatal("preview changed catalog")
	}
	invokeCodXS(t, 0, "catalog", "create", "docs", "https://example.org")
	invokeCodXS(t, 1, "catalog", "create", "docs", "https://example.org")
	invokeCodXS(t, 0, "catalog", "edit", "docs", "https://example.org/v2")
	for _, n := range []string{"one", "two"} {
		d := invokeCodXS(t, 0, "mcp", "preview", n)
		if d["changed"] != false || len(d["inherited"].([]any)) != 1 {
			t.Fatal(d)
		}
	}
	invokeCodXS(t, 0, "catalog", "drop", "docs")
	if raw, e := os.ReadFile(path); e != nil || !bytes.Equal(raw, contents) {
		t.Fatal("external TOML changed")
	}
	id := invokeCodXS(t, 0, "show", "one")["id"].(string)
	if _, e := a.operation("one", id, "model", "one", "fixture"); e != nil {
		t.Fatal(e)
	}
	invokeCodXS(t, 0, "rename", "one", "prev")
	invokeCodXS(t, 0, "rename", "two", "one")
	for _, args := range [][]string{{"remove", "one"}, {"yolo", "one", "on", "--confirm"}, {"default", "one"}, {"daemon", "status", "one"}} {
		if _, e := a.operation("one", id, args...); e == nil {
			t.Fatalf("stale selection accepted %v", args)
		}
	}
	if invokeCodXS(t, 0, "show", "one")["yolo"] != false {
		t.Fatal("wrong identity")
	}
}

func TestFirstUseNoSourceAfterRemoval(t *testing.T) {
	root := setupCodXS(t)
	t.Chdir(root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_CODEX_BIN", exe)
	t.Setenv("CODEX_HOME", t.TempDir())
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	if len(run("list")["profiles"].([]any)) != 0 {
		t.Fatal("expected empty registry")
	}
	const src, dst = "account-1234567890", "account-1234567891"
	old := run("add", "old")
	run("sharing", "source", "old")
	for _, k := range []string{"mcp", "skills", "auto"} {
		run("sharing", k, "on")
	}
	run("remove", "old")
	if _, err := os.Stat(old["home"].(string)); err != nil {
		t.Fatal(err)
	}
	added := run("add", src)
	home, dir := t.TempDir(), t.TempDir()
	marker := filepath.Join(home, "auth.json")
	if err := os.WriteFile(marker, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	imported := run("import", "--home", home, dst)
	run("default", dst)
	run("workspace", "start-dir", dst, dir)
	a := New("test")
	prefs := config.Preferences{Model: "fixture"}
	status := run("sharing", "status")
	if status["auto"] != true || status["source"] != "" {
		t.Fatal(status)
	}
	for _, pr := range []object{added, imported} {
		n, id := pr["name"].(string), pr["id"].(string)
		run("model", n, "fixture")
		t.Setenv("CODXS_TEST_CWD", root)
		t.Setenv("CODXS_TEST_LAUNCH_HOME", pr["home"].(string))
		if err := a.launch(n, id, prefs, true); err != nil {
			t.Fatal(err)
		}
		if a.open([]string{"--id", id}) != 0 {
			t.Fatal("pinned open")
		}
	}
	t.Setenv("CODXS_TEST_CWD", dir)
	if a.open(nil) != 0 {
		t.Fatal("default")
	}
	run("sharing", "source", src)
	run("sharing", "recipient", dst, "on")
	status = run("sharing", "status")
	if status["source"] != src || len(status["recipients"].([]any)) != 1 || status["approved"] != false {
		t.Fatal(status)
	}
	t.Setenv("CODXS_TEST_CWD", root)
	if err := a.launch(dst, imported["id"].(string), prefs, true); err != nil || run("sharing", "status")["approved"] != false {
		t.Fatal(err)
	}
	run("sharing", "enabled", "off")
	invokeCodXS(t, 1, "sharing", "sync", "auto")
	t.Setenv("CODXS_TEST_CWD", dir)
	if a.open(nil) != 0 {
		t.Fatal("paused sharing")
	}
	run("sharing", "enabled", "on")
	status = run("sharing", "status")
	if status["auto"] != false || status["approved"] != false || status["source"] != src || !status["enabled"].(bool) {
		t.Fatal(status)
	}
	if run("sharing", "preview")["review"] == "" {
		t.Fatal("missing preview")
	}
	run("remove", dst)
	if b, err := os.ReadFile(marker); err != nil || string(b) != "synthetic" {
		t.Fatal("import modified")
	}
}
