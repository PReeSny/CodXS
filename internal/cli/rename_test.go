package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestRenameProfile(t *testing.T) {
	root := setupCodXS(t)
	invokeCodXS(t, 0, "add", "--description", "PRIVATE_MARKER", "original")
	invokeCodXS(t, 0, "add", "other")
	invokeCodXS(t, 0, "bind", "original", root)
	if err := config.Update(func(c *config.Config) error {
		c.Profiles["original"] = config.SetMCPExcluded(c.Profiles["original"], "demo", true)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	original := c.Profiles["original"]
	invokeCodXS(t, 2, "rename", "original")
	invokeCodXS(t, 1, "rename", "original", "OTHER")
	invokeCodXS(t, 1, "rename", "original", "../bad")
	invokeCodXS(t, 1, "rename", "missing", "valid")
	preview := invokeCodXS(t, 0, "--dry-run", "rename", "original", "new")
	if preview["id"] != original.ID || preview["changed"] != true {
		t.Fatal("bad preview")
	}
	invokeCodXS(t, 0, "show", "original")
	invokeCodXS(t, 1, "show", "new")
	invokeCodXS(t, 0, "rename", "original", "new")
	invokeCodXS(t, 1, "show", "original")
	if invokeCodXS(t, 0, "rename", "new", "new")["changed"] != false {
		t.Fatal("identity rename changed registration")
	}
	c, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.DefaultProfile != "new" || !reflect.DeepEqual(original, c.Profiles["new"]) {
		t.Fatal("lost profile metadata")
	}
	if len(c.Bindings) != 1 {
		t.Fatal("lost bindings")
	}
	for _, v := range c.Bindings {
		if v != "new" {
			t.Fatal("stale binding")
		}
	}
	if err = config.WithProfile("original", original, func() error { t.Fatal("stale launch"); return nil }); err == nil {
		t.Fatal("stale name accepted")
	}
}

func TestRenameExternalAndRollback(t *testing.T) {
	root := setupCodXS(t)
	home := filepath.Join(root, "fixture-home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	original := invokeCodXS(t, 0, "import", "--home", home, "sample")
	data := invokeCodXS(t, 0, "rename", "sample", "conta")
	if data["id"] != original["id"] || data["home"] != original["home"] || data["external"] != true {
		t.Fatal("reference changed")
	}
	invokeCodXS(t, 0, "rollback", "conta", original["id"].(string))
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal("external directory changed")
	}
}

func TestConcurrentRenameSingleWinner(t *testing.T) {
	setupCodXS(t)
	invokeCodXS(t, 0, "add", "demo")
	var wg sync.WaitGroup
	results := make(chan error, 3)
	for _, name := range []string{"a", "b", "c"} {
		wg.Go(func() {
			results <- config.Update(func(c *config.Config) error { _, e := c.Rename("demo", name); return e })
		})
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("expected one winner, got %d", wins)
	}
}
