package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestD01OfflinePeer(t *testing.T) {
	for _, mode := range []string{"on", "off"} {
		t.Run(mode, func(t *testing.T) {
			root := setupCodXS(t)
			run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
			good := run("add", "alpha")
			bad := run("add", "beta")
			run("default", "alpha")
			run("bind", "beta", root)
			run("sharing", "instructions", mode)
			home := bad["home"].(string)
			parked := filepath.Join(root, "offline")
			if err := os.Rename(home, parked); err != nil {
				t.Fatal(err)
			}
			app := &App{}
			cfg, _, _, err := app.monitorInputs("", "")
			if err != nil || len(cfg.Profiles) != 1 || cfg.Profiles["alpha"].ID != good["id"] {
				t.Errorf("opening UI: %v", err)
			}
			if cfg != nil && config.Save(cfg) == nil {
				t.Fatal("saved partial view")
			}
			if _, _, _, err := app.monitorInputs("beta", ""); err == nil {
				t.Error("offline target accepted")
			}
			if _, err := config.Load(); err == nil {
				t.Error("strict load lost diagnostic")
			}
			got := run("list")
			failed, _ := got["failed"].([]any)
			if len(got["profiles"].([]any)) != 1 || len(failed) != 1 || failed[0] != "beta" {
				t.Fatal(got)
			}
			run("show", "--id", good["id"].(string))
			run("workspace", "select", "alpha")
			run("effective", "alpha")
			if pr, ok, err := app.profile("alpha"); err != nil || !ok || pr.ID != good["id"] {
				t.Errorf("profile lookup: %v", err)
			}
			if _, pr, err := app.resolveSessionProfile(root, "alpha"); err != nil || pr.ID != good["id"] {
				t.Errorf("session lookup: %v", err)
			}
			if _, _, err := app.resolveSessionProfile(root, ""); err == nil {
				t.Error("session selected offline binding")
			}
			if _, ok, _ := app.profile("beta"); ok {
				t.Error("offline profile returned")
			}
			run("daemon", "status", "alpha")
			run("sharing", "status")
			invokeCodXS(t, 1, "current", root)
			invokeCodXS(t, 1, "show", "beta")
			invokeCodXS(t, 1, "default", "beta")
			run("default", "--clear")
			run("workspace", "default", "alpha")
			if err := os.Mkdir(home, 0700); err != nil {
				t.Fatal(err)
			}
			invokeCodXS(t, 1, "show", "beta")
			if err := os.Remove(home); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(parked, home); err != nil {
				t.Fatal(err)
			}
			if got := run("current", root); got["id"] != bad["id"] {
				t.Fatal("binding changed", got)
			}
			if got := run("list"); len(got["profiles"].([]any)) != 2 || got["default"] != "alpha" {
				t.Fatal(got)
			}
		})
	}
}
