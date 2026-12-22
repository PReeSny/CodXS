package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	"golang.org/x/sys/windows"
)

func TestP02P03Inventory(t *testing.T) {
	root := setupCodXS(t)
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	registry := func() []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return b
	}
	ids := map[string]string{}
	add := func(name string) string {
		data := invokeCodXS(t, 0, "add", name)
		ids[name] = data["id"].(string)
		return data["home"].(string)
	}
	move := func(src, dst string) {
		t.Helper()
		if err := os.Rename(src, dst); err != nil {
			t.Fatal(err)
		}
	}
	check := func(label string, available, missing []string, reason string) {
		t.Helper()
		before := registry()
		for _, cmd := range [][]string{{"list"}, {"--json", "list"}, {"workspace", "list"}, {"--json", "workspace", "list"}} {
			t.Run(label+"/"+strings.Join(cmd, "_"), func(t *testing.T) {
				var out, diag bytes.Buffer
				app := App{Out: &out, Err: &diag}
				code := app.Run(cmd)
				if !bytes.Equal(before, registry()) {
					t.Fatal("inventory changed the registry")
				}
				if code != 0 && code != 1 || (code == 0) != (reason == "") {
					t.Errorf("exit=%d, expected error %q", code, reason)
				}
				if len(cmd) == 1 {
					if reason == "conflict_or_unavailable" {
						if diag.Len() == 0 || out.Len() != 0 {
							t.Fatal("missing registry error")
						}
						return
					}
					var warnings strings.Builder
					for _, name := range missing {
						warnings.WriteString("profile " + name + " directory changed or unavailable\n")
					}
					if diag.String() != warnings.String() {
						t.Errorf("diagnostic %q", diag.String())
					}
					if len(available) == 0 {
						if len(missing) > 0 && out.Len() != 0 || len(missing) == 0 && !strings.Contains(out.String(), "No profiles") {
							t.Errorf("unexpected output %q", out.String())
						}
						return
					}
					lines := strings.Split(strings.TrimSpace(out.String()), "\n")
					if len(lines) != len(available)+1 {
						t.Fatal(out.String())
					}
					for i, n := range available {
						if !strings.HasPrefix(lines[i+1], n+"\t") {
							t.Fatal(lines[i+1])
						}
					}
					return
				}
				var env object
				if err := json.Unmarshal(out.Bytes(), &env); err != nil {
					t.Fatal(err, out.String())
				}
				if env["version"] != float64(1) || env["code"] != float64(code) || env["ok"] != (code == 0) || env["dry_run"] != false {
					t.Fatal(env)
				}
				_, hasData := env["data"]
				_, hasPartial := env["partial"]
				if reason != "" {
					if env["error"] != reason || hasData || hasPartial || diag.String() != reason+"\n" {
						t.Errorf("failure %v stderr %q", env, diag.String())
					}
					return
				}
				if _, ok := env["error"]; ok || diag.Len() != 0 || env["partial"] != (len(missing) > 0) {
					t.Errorf("success %v stderr %q", env, diag.String())
				}
				data, ok := env["data"].(object)
				if !ok {
					t.Fatal("missing data")
				}
				failed, present := data["failed"]
				if present != (len(missing) > 0) {
					t.Errorf("failed=%v", failed)
				}
				if present {
					var names []string
					for _, v := range failed.([]any) {
						names = append(names, v.(string))
					}
					if !slices.Equal(names, missing) {
						t.Errorf("failed=%v want %v", names, missing)
					}
				}
				key := "workspaces"
				if cmd[0] == "--json" && cmd[1] == "list" {
					key = "profiles"
				}
				rows, ok := data[key].([]any)
				if !ok || len(rows) != len(available) {
					t.Fatal(data)
				}
				for i, n := range available {
					row := rows[i].(object)
					if row["name"] != n || row["id"] != ids[n] {
						t.Fatal(row)
					}
				}
			})
		}
	}
	check("empty", nil, nil, "")
	a := add("alpha")
	check("one", []string{"alpha"}, nil, "")
	parked := filepath.Join(root, "offline")
	move(a, parked)
	check("one-offline", nil, []string{"alpha"}, "query_unavailable")
	move(parked, a)
	b := add("beta")
	invokeCodXS(t, 0, "default", "beta")
	all := []string{"alpha", "beta"}
	saved := registry()
	check("healthy", all, nil, "")
	other := filepath.Join(root, "elsewhere")
	move(b, other)
	check("mixed", []string{"alpha"}, []string{"beta"}, "")
	move(a, parked)
	check("all-offline", nil, all, "query_unavailable")
	move(other, b)
	check("partial-return", []string{"beta"}, []string{"alpha"}, "")
	move(parked, a)
	check("full-return", all, nil, "")
	func() {
		p, err := windows.UTF16PtrFromString(b)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h)
		if _, err := config.DirectoryID(b); err == nil {
			t.Fatal("ineffective lock")
		}
		check("locked", []string{"alpha"}, []string{"beta"}, "")
	}()
	check("unlocked", all, nil, "")
	if !bytes.Equal(registry(), saved) {
		t.Fatal("registration changed")
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	check("invalid", nil, nil, "conflict_or_unavailable")
	if err := os.WriteFile(path, saved, 0600); err != nil {
		t.Fatal(err)
	}
	check("restored", all, nil, "")
}

func TestP03CollectiveStatus(t *testing.T) {
	root := setupCodXS(t)
	dir := invokeCodXS(t, 0, "add", "beta")["home"].(string)
	if err := os.Rename(dir, filepath.Join(root, "offline")); err != nil {
		t.Fatal(err)
	}
	// Resolve an isolated executable for status. No offline profile should be probed.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_CODEX_BIN", exe)
	for _, args := range [][]string{{"status", "--all"}, {"daemon", "status"}, {"daemon", "status", "--all"}} {
		var out, diag bytes.Buffer
		app := App{Out: &out, Err: &diag}
		if code := app.Run(args); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "beta directory changed or unavailable") {
			t.Errorf("%v: exit=%d stdout=%q stderr=%q", args, code, out.String(), diag.String())
		}
	}
}
