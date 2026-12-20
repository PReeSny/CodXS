package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func setupCodXS(t *testing.T) string {
	root := t.TempDir()
	t.Setenv("CODXS_CATALOG_HOME", "")
	t.Setenv("CODXS_HOME", filepath.Join(root, "registry"))
	t.Setenv("CODXS_PROFILES_HOME", filepath.Join(root, "managed"))
	return root
}
func invokeCodXS(t *testing.T, code int, args ...string) object {
	t.Helper()
	var out, diag bytes.Buffer
	a := App{Out: &out, Err: &diag}
	if got := a.Run(append([]string{"--json"}, args...)); got != code {
		t.Fatalf("%s expected %d got %d %s", args[0], code, got, diag.String())
	}
	var data object
	if json.Unmarshal(out.Bytes(), &data) != nil || data["version"] != float64(1) || data["code"] != float64(code) || data["ok"] != (code == 0) || strings.Contains(out.String()+diag.String(), "PRIVATE_MARKER") {
		t.Fatalf("invalid envelope %s", args[0])
	}
	if code == 0 && diag.Len() != 0 {
		t.Fatal("unexpected stderr")
	}
	v, _ := data["data"].(object)
	return v
}
func TestAdoptByReference(t *testing.T) {
	root := setupCodXS(t)
	home := filepath.Join(root, "fixture-home")
	files := []string{"auth.json", "config.toml", "sessions/one.jsonl", "sessions/two.jsonl.zst", "history.jsonl", "skills/demo/SKILL.md", "state_5.sqlite", "state_5.sqlite-wal", "session_index.jsonl"}
	const value = "cli_auth_credentials_store=\"keyring\"\nmcp_oauth_credentials_store=\"auto\"\n[mcp_servers.demo]\ncommand=\"PRIVATE_MARKER\"\n"
	for _, name := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	invokeCodXS(t, 0, "--dry-run", "import", "--home", home, "alpha")
	invokeCodXS(t, 1, "show", "alpha")
	invokeCodXS(t, 1, "add", "--home", home, "alpha")
	data := invokeCodXS(t, 0, "import", "--home", home, "alpha")
	id := data["id"].(string)
	if id == "" || !sameTestDir(data["home"].(string), home) {
		t.Fatalf("unexpected mapping: id=%q home=%q expected directory=%q", id, data["home"], home)
	}
	if got := invokeCodXS(t, 0, "import", "--home", home, "alpha"); got["changed"] != false || got["id"] != id {
		t.Fatal("not idempotent")
	}
	invokeCodXS(t, 1, "import", "--home", home, "bravo")
	invokeCodXS(t, 1, "remove", "--delete-home", "--yes", "alpha")
	invokeCodXS(t, 1, "rollback", "alpha", "wrong")
	invokeCodXS(t, 0, "--dry-run", "rollback", "alpha", id)
	invokeCodXS(t, 0, "show", "alpha")
	invokeCodXS(t, 0, "rollback", "alpha", id)
	invokeCodXS(t, 1, "show", "alpha")
	count := 0
	err := filepath.WalkDir(home, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			count++
			b, err := os.ReadFile(path)
			if err != nil || string(b) != value {
				t.Fatal("home modified")
			}
		}
		return nil
	})
	if err != nil || count != len(files) {
		t.Fatal("file set changed")
	}
}
func TestCodXSContract(t *testing.T) {
	setupCodXS(t)
	invokeCodXS(t, 0, "capabilities")
	invokeCodXS(t, 0, "list")
	invokeCodXS(t, 0, "doctor")
	invokeCodXS(t, 2, "PRIVATE_MARKER")
	invokeCodXS(t, 0, "--dry-run", "add", "alpha")
	invokeCodXS(t, 1, "show", "alpha")
	invokeCodXS(t, 0, "add", "--description", "PRIVATE_MARKER", "alpha")
	invokeCodXS(t, 0, "add", "beta")
	invokeCodXS(t, 0, "--dry-run", "default", "beta")
	if invokeCodXS(t, 0, "default")["default"] != "alpha" {
		t.Fatal("dry-run changed default")
	}
	invokeCodXS(t, 0, "default", "beta")
	if invokeCodXS(t, 0, "current")["name"] != "beta" {
		t.Fatal("incorrect default")
	}
	invokeCodXS(t, 0, "--dry-run", "remove", "alpha")
	invokeCodXS(t, 0, "show", "alpha")
	invokeCodXS(t, 0, "remove", "alpha")
	c, err := config.Load()
	if err != nil || len(c.Profiles) != 1 {
		t.Fatal("bad registry")
	}
}

func TestInteractiveImportDefault(t *testing.T) {
	root := setupCodXS(t)
	a := New("test")
	for _, n := range []string{"first", "second", "third"} {
		h := filepath.Join(root, n)
		if err := os.Mkdir(h, 0700); err != nil {
			t.Fatal(err)
		}
		id, err := config.DirectoryID(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, e := a.operation("", "", "confirm-import", h, n, "wrong", "default"); e == nil {
			t.Fatal("changed directory")
		}
		mode := "default"
		if n == "first" {
			mode = "keep"
		}
		if _, e := a.operation("", "", "confirm-import", h, n, id, mode); e != nil {
			t.Fatal(e)
		}
		c, e := config.Load()
		if e != nil {
			t.Fatal(e)
		}
		if pr := c.Profiles[n]; !pr.External || pr.Identity != id || !sameTestDir(pr.CodexHome, h) {
			t.Fatalf("%s: external=%t home=%q expected directory=%q identity=%q want=%q", n, pr.External, pr.CodexHome, h, pr.Identity, id)
		}
		if n == "first" && c.DefaultProfile != "" || n != "first" && c.DefaultProfile != "second" {
			t.Fatal(c.DefaultProfile)
		}
	}
}
