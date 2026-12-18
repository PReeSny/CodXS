package sharedmcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCatalogConcurrentPublishAndReplay(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := Locked(root, func(c *Catalog) error {
				before, _ := json.Marshal(c)
				if e := c.Mutate("mcp", "create", fmt.Sprintf("m%d", i), `["sample"]`); e != nil {
					return e
				}
				return c.Publish(root, before)
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	c, err := Load(root)
	if err != nil || len(c.Servers) != 8 {
		t.Fatal("lost writes", err)
	}
	// Publication succeeded but the process exited before projecting to a home.
	home := t.TempDir()
	file := filepath.Join(home, "config.toml")
	base := "# keep\r\nmodel='local'\r\n"
	mustWrite(t, file, base)
	if r, e := c.SyncMCP(home, nil, true); e != nil || !r.Changed {
		t.Fatal(e)
	}
	if r, e := c.SyncMCP(home, nil, true); e != nil || r.Changed {
		t.Fatal(e)
	}
	local := strings.Replace(mustRead(t, file), "sample", "custom", 1)
	mustWrite(t, file, local)
	if _, e := c.SyncMCP(home, nil, true); e == nil || mustRead(t, file) != local {
		t.Fatal("manual change destroyed")
	}
	prev := filepath.Join(root, "revisions", c.Previous+".json")
	mustWrite(t, prev, "{}")
	if !errors.Is(c.Restore(root, "", "catalog"), ErrStorage) {
		t.Fatal("corrupt rollback accepted")
	}
}

func TestCatalogNativeCommands(t *testing.T) {
	if !foreignCommand(`C:\bin\helper.exe`, "linux") || !foreignCommand("/opt/helper", "windows") || foreignCommand("helper", "linux") {
		t.Fatal("native command check")
	}
	if !errors.Is(checkServer(map[string]any{"command": "tool", "args": []string{"--access-token", "PRIVATE_MARKER"}}), ErrUnsafe) {
		t.Fatal("literal credential option accepted")
	}
}
func TestCatalogAdapters(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.json")
	mustWrite(t, path, `{"mcpServers":{"docs":{"type":"http","url":"https://example.org","headers":{"Authorization":"${DOCS_TOKEN}"}},"run":{"type":"stdio","command":"test","env":{"NODE_PATH":"${NODE_PATH}"}}}}`)
	c, _ := Load(dir)
	for _, n := range []string{"docs", "run"} {
		if e := c.Mutate("mcp", "import", n, path); e != nil {
			t.Fatal(n, e)
		}
	}
	mustWrite(t, filepath.Join(dir, "config.toml"), "# untouched")
	if _, e := c.SyncMCP(dir, nil, true); e != nil {
		t.Fatal(e)
	}
	out := mustRead(t, filepath.Join(dir, "config.toml"))
	for _, part := range []string{"env_http_headers", "DOCS_TOKEN", "env_vars", "NODE_PATH"} {
		if !strings.Contains(out, part) {
			t.Fatal("missing adapter field", part)
		}
	}
	for _, spec := range []string{`["tool","--api-key","PRIVATE_MARKER"]`, "https://example.org/path?token=x", `{"command":"bad","env":{"API_KEY":"PRIVATE_MARKER"}}`, `{"url":"https://example.org","bearer_token_env_var":"CODEX_API_KEY"}`} {
		if c.Mutate("mcp", "create", "unsafe", spec) == nil {
			t.Fatal("unsafe spec accepted")
		}
	}
}

func TestSkillOwnershipAndRecovery(t *testing.T) {
	root, home, src := t.TempDir(), t.TempDir(), t.TempDir()
	c, _ := Load(root)
	doc := "---\nname: demo\ndescription: local\n---\nhello"
	path := filepath.Join(src, "SKILL.md")
	mustWrite(t, path, doc)
	if e := c.Mutate("skills", "create", "demo", src); e != nil {
		t.Fatal(e)
	}
	r, e := c.SyncSkills(home, false)
	if e != nil || len(r.Install) != 1 {
		t.Fatal(r, e)
	}
	if _, e = os.Stat(filepath.Join(home, "skills")); !os.IsNotExist(e) {
		t.Fatal("preview wrote")
	}
	if _, e = c.SyncSkills(home, true); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(home, "skills", "demo")
	if e = os.Rename(dir, filepath.Join(home, ".interrupted")); e != nil {
		t.Fatal(e)
	}
	if _, e = c.SyncSkills(home, true); e != nil {
		t.Fatal(e)
	}
	local := filepath.Join(dir, "SKILL.md")
	mustWrite(t, local, doc+" edited")
	delete(c.Skills, "demo")
	r, e = c.SyncSkills(home, true)
	if e != nil || len(r.Conflicts) != 1 || mustRead(t, local) != doc+" edited" {
		t.Fatal("lost edits")
	}
	if os.Symlink(path, filepath.Join(src, "linked")) == nil {
		if e = c.Mutate("skills", "create", "demo", src); e == nil {
			t.Fatal("link accepted")
		}
	}
}

func TestCatalogInterruptedPublisher(t *testing.T) {
	if root := os.Getenv("CODXS_TEST_INTERRUPTED_ROOT"); root != "" {
		err := Locked(root, func(c *Catalog) error {
			before, _ := json.Marshal(c)
			if err := c.Mutate("mcp", "create", "docs", "https://example.org"); err != nil {
				return err
			}
			if err := c.Publish(root, before); err != nil {
				return err
			}
			os.Exit(42) // simulate loss after commit while still holding the writer lock
			return nil
		})
		t.Fatal(err)
	}
	root, home := t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(home, "config.toml"), "model='private'\n")
	child := exec.Command(os.Args[0], "-test.run=^TestCatalogInterruptedPublisher$")
	child.Env = append(os.Environ(), "CODXS_TEST_INTERRUPTED_ROOT="+root)
	if err := child.Run(); err == nil || child.ProcessState.ExitCode() != 42 {
		t.Fatal(err)
	}
	err := Locked(root, func(c *Catalog) error {
		r, err := c.SyncMCP(home, nil, true)
		if err != nil || !r.Changed {
			t.Fatal("failed recovery", err)
		}
		if err := c.Restore(root, "", "catalog"); err != nil {
			return err
		}
		_, err = c.SyncMCP(home, nil, true)
		return err
	})
	if err != nil || mustRead(t, filepath.Join(home, "config.toml")) != "model='private'\n" {
		t.Fatal("failed restore", err)
	}
}
