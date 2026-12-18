package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedOpenAndSharing(t *testing.T) {
	root := setupCodXS(t)
	t.Chdir(root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_CODEX_BIN", exe)
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	src := run("add", "mother")["home"].(string)
	dst := t.TempDir()
	save := func(path, s string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	local := "model='fixture'\napproval_policy='never'\nsandbox_mode='danger-full-access'\n[mcp_servers.keep]\nurl='https://example.org/mine'\n"
	file := filepath.Join(dst, "config.toml")
	save(file, local)
	save(filepath.Join(dst, "auth.json"), "PRIVATE_MARKER")
	def := "[mcp_servers.keep]\nurl='https://example.org/theirs'\n[mcp_servers.extra]\nurl='https://example.org/shared'\n"
	save(filepath.Join(src, "config.toml"), def)
	id := run("import", "--home", dst, "target")["id"].(string)
	run("default", "target")
	run("model", "target", "fixture")
	run("bind", "mother", root)
	if d := run("effective"); d["id"] != id || d["yolo"] != "On" {
		t.Fatal(d)
	}
	run("sharing", "source", "mother")
	run("sharing", "mcp", "on")
	run("sharing", "auto", "on")
	run("sharing", "recipient", "target", "on")
	a := App{Out: io.Discard, Err: io.Discard}
	t.Setenv("CODXS_TEST_LAUNCH_HOME", dst)
	if a.open(nil) != 0 {
		t.Fatal("pending review blocked local launch")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != local || run("sharing", "status")["approved"] != false {
		t.Fatal("unapproved resources applied")
	}
	review := run("sharing", "preview")["review"].(string)
	run("sharing", "sync", review)
	check := func() {
		b, _ := os.ReadFile(file)
		auth, _ := os.ReadFile(filepath.Join(dst, "auth.json"))
		if !strings.HasPrefix(string(b), local) || !strings.Contains(string(b), "example.org/shared") || strings.Contains(string(b), "theirs") || string(auth) != "PRIVATE_MARKER" {
			t.Fatal("bad projection")
		}
	}
	check()
	save(file, local)
	if a.open(nil) != 0 {
		t.Fatal("default selection")
	}
	check()
	run("default", "mother")
	if a.open([]string{"--id", id}) != 0 || a.open([]string{"--id", "missing"}) == 0 {
		t.Fatal("pinned selection")
	}
	save(filepath.Join(src, "config.toml"), strings.ReplaceAll(def, "shared", "edited"))
	if a.open([]string{"--id", id}) != 0 || run("sharing", "status")["approved"] != false {
		t.Fatal("source change must revoke sync approval and preserve launch")
	}
	check()
	run("sharing", "recipient", "target", "off")
	save(file, local)
	run("sharing", "sync", run("sharing", "preview")["review"].(string))
	if b, _ := os.ReadFile(file); string(b) != local {
		t.Fatal("opt out")
	}
}
