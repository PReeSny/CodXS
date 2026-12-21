package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestD06PartialRecipients(t *testing.T) {
	root := setupCodXS(t)
	run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
	src := run("add", "source")["home"].(string)
	run("add", "healthy")
	guests := []any{"guest1", "guest2"}
	for _, guest := range guests {
		n := guest.(string)
		home := filepath.Join(root, n)
		if err := os.Mkdir(home, 0700); err != nil {
			t.Fatal(err)
		}
		run("import", "--home", home, n)
		run("sharing", "recipient", n, "on")
	}
	putResource(t, src, "config.toml", "[mcp_servers.docs]\nurl='https://example.com/'\n")
	const skill = "skills/guide/SKILL.md"
	putResource(t, src, skill, "---\nname: guide\ndescription: Guide\n---\nHelp")
	putResource(t, src, "AGENTS.md", "Rules")
	for step := 0; step < 4; step++ {
		want := guests
		if step >= 2 {
			n := guests[step-2].(string)
			putResource(t, filepath.Join(root, n), "config.toml", "")
			want = guests[step-1:]
		}
		pre := run("sharing", "preview")
		d := run("sharing", "sync", pre["review"].(string))
		for _, v := range []object{pre, d} {
			for _, k := range []string{"pending", "failed"} {
				if !reflect.DeepEqual(v[k], want) {
					t.Errorf("step %d %s=%v, want %v", step, k, v[k], want)
				}
			}
			for _, guest := range guests {
				n := guest.(string)
				if v["profiles"].(object)[n].(object)["recipient"] != true {
					t.Errorf("missing consent for %s at %d", n, step)
				}
			}
		}
		if len(want) > 0 && d["status"] != "Sync failed" || len(want) == 0 && d["status"] == "Sync failed" {
			t.Fatal(d["status"])
		}
		for _, n := range []string{"guest1", "guest2"} {
			for _, file := range []string{"AGENTS.md", skill} {
				if _, err := os.Stat(filepath.Join(root, n, file)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
