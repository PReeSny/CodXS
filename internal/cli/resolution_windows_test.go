package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func putResource(t *testing.T, home, name, text string) {
	t.Helper()
	path := filepath.Join(home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestD02IndependentResolution(t *testing.T) {
	for _, kind := range []string{"instructions", "mcp", "skills", "both"} {
		t.Run(kind, func(t *testing.T) {
			setupCodXS(t)
			run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
			src := run("add", "origin")["home"].(string)
			dst := run("add", "target")["home"].(string)
			const mcp = "config.toml"
			const skill = "skills/guide/SKILL.md"
			local := map[string]string{}
			if kind == "mcp" || kind == "both" {
				const server = "[mcp_servers.docs]\nurl='https://example.com/"
				putResource(t, src, mcp, server+"source'\n")
				local[mcp] = server + "local'\n"
			}
			if kind == "skills" || kind == "both" {
				const header = "---\nname: guide\ndescription: Guide\n---\n"
				putResource(t, src, skill, header+"Shared")
				local[skill] = header + "Private"
			}
			for file, content := range local {
				putResource(t, dst, file, content)
			}
			const file = "AGENTS.md"
			putResource(t, src, file, "Rule")
			preview := func() object { return run("sharing", "preview") }
			sync := func(args ...string) object {
				return run(append([]string{"sharing", "sync", preview()["review"].(string)}, args...)...)
			}
			sync()
			read := func(name string) string {
				t.Helper()
				b, err := os.ReadFile(filepath.Join(dst, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			const note = "Local ç\r\nno newline"
			putResource(t, dst, file, strings.Replace(read(file), "Rule", "Edit", 1)+note)
			for _, verb := range []string{"keep", "restore", "remove", "rollback", "restore"} {
				result := sync("--"+verb+"-instructions", "target")
				next := preview()
				plan := func(d object) any { return d["profiles"].(object)["target"].(object)["instructions"] }
				if !reflect.DeepEqual(result["pending"], next["pending"]) || !reflect.DeepEqual(plan(result), plan(next)) {
					t.Errorf("%s returned pending=%v plan=%v, next preview pending=%v plan=%v", verb, result["pending"], plan(result), next["pending"], plan(next))
				}
				if verb == "restore" && kind != "instructions" && (!reflect.DeepEqual(result["pending"], []any{"target"}) || result["status"] == "Updated") {
					t.Errorf("%s conflict hidden: %v %v", kind, result["status"], result["pending"])
				}
				if verb == "restore" && kind == "instructions" && len(result["pending"].([]any)) != 0 {
					t.Error("resolved conflict still pending")
				}
				if !strings.HasSuffix(read(file), note) {
					t.Fatal("personal bytes changed")
				}
				for name, content := range local {
					if read(name) != content {
						t.Errorf("local %s changed", name)
					}
				}
			}
		})
	}
}
