package cli

import (
	"encoding/json"
	"github.com/PReeSny/codxs/internal/config"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutomaticManagedResources(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
	add := func(n string) string { return run("add", n)["home"].(string) }
	put := func(h, k, v string) {
		t.Helper()
		p := filepath.Join(h, k)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(h, k string) string {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(h, k))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	status := func() object { return run("sharing", "status") }
	s := status()
	for _, k := range []string{"enabled", "auto", "mcp", "skills", "instructions"} {
		if s[k] != true {
			t.Fatal(k)
		}
	}
	run("import", "--home", t.TempDir(), "external")
	src := add("zulu")
	id := status()["source_id"]
	if status()["source"] != "zulu" || id == "" {
		t.Fatal(status())
	}
	const doc = "AGENTS.md"
	const skill = "skills/example/SKILL.md"
	const file = "config.toml"
	update := func(v string) {
		put(src, doc, "Common "+v)
		put(src, skill, "---\nname: example\ndescription: Test\n---\n"+v)
		put(src, file, "[mcp_servers.web]\nurl='https://example.org/"+v+"'\n[mcp_servers.tool]\ncommand='fixture'\n")
	}
	update("one")
	a := add("alpha")
	run("default", "alpha")
	update("two")
	b := add("beta")
	for _, h := range []string{a, b} {
		if !strings.Contains(read(h, doc), "Common two") || !strings.Contains(read(h, skill), "two") || !strings.Contains(read(h, file), "example.org/two") || strings.Contains(read(h, file), "fixture") {
			t.Fatal("independent projection")
		}
	}
	run("sharing", "skills", "off")
	update("three")
	run("sharing", "sync", "auto")
	if strings.Contains(read(a, skill), "three") || !strings.Contains(read(a, doc), "three") {
		t.Fatal("skill scope")
	}
	run("sharing", "mcp", "off")
	update("four")
	run("sharing", "sync", "auto")
	if strings.Contains(read(a, file), "four") || !strings.Contains(read(a, doc), "four") {
		t.Fatal("instruction scope")
	}
	run("sharing", "instructions", "off")
	run("sharing", "skills", "on")
	update("five")
	run("sharing", "sync", "auto")
	if strings.Contains(read(a, doc), "five") || !strings.Contains(read(a, skill), "five") {
		t.Fatal("disabled instructions")
	}
	run("sharing", "auto", "off")
	update("six")
	add("gamma")
	if strings.Contains(read(a, skill), "six") {
		t.Fatal("auto disabled")
	}
	run("sharing", "sync", run("sharing", "preview")["review"].(string))
	if !strings.Contains(read(a, skill), "six") {
		t.Fatal("manual")
	}
	run("sharing", "enabled", "off")
	update("seven")
	add("delta")
	if strings.Contains(read(a, skill), "seven") || status()["source_id"] != id {
		t.Fatal("paused")
	}
	run("sharing", "enabled", "on")
	run("remove", "zulu")
	add("another")
	if status()["source"] != "" || run("workspace", "select", "alpha")["default"] != true {
		t.Fatal("silent election")
	}
	run("sharing", "source", "beta")
	if status()["source"] != "beta" || run("workspace", "select", "alpha")["default"] != true {
		t.Fatal("independence")
	}
}
func TestProtectedChangesStayPending(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
	src := run("add", "origin")["home"].(string)
	dst := run("add", "peer")["home"].(string)
	put := func(k, v string) {
		if e := os.WriteFile(filepath.Join(src, k), []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(k string) string {
		b, e := os.ReadFile(filepath.Join(dst, k))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	const file = "config.toml"
	const doc = "AGENTS.md"
	put(file, "[mcp_servers.tool]\ncommand='first'\n")
	run("sharing", "sync", run("sharing", "preview")["review"].(string))
	put(file, "[mcp_servers.tool]\ncommand='second'\n[mcp_servers.web]\nurl='https://example.org/new'\n")
	run("sharing", "sync", "auto")
	if v := read(file); !strings.Contains(v, "first") || strings.Contains(v, "second") || !strings.Contains(v, "example.org/new") {
		t.Fatal("review boundary")
	}
	put(file, "[broken")
	put(doc, "Safe instructions")
	run("sharing", "sync", "auto")
	if !strings.Contains(read(doc), "Safe instructions") {
		t.Fatal("blocked by unrelated source")
	}
	run("sharing", "sync", "auto")
	path, _ := config.ConfigPath()
	before, _ := os.Stat(path)
	run("sharing", "sync", "auto")
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) {
		t.Fatal("idle registry rewrite")
	}
}
func TestLegacyInstructionConsent(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	src := run("add", "source")
	dst := run("add", "peer")
	path, _ := config.ConfigPath()
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var c map[string]any
	if e = json.Unmarshal(raw, &c); e != nil {
		t.Fatal(e)
	}
	c["sharing"] = map[string]any{"SourceID": src["id"], "Auto": true, "Approved": true, "MCP": true, "Skills": false}
	raw, _ = json.Marshal(c)
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	file := func(x object) string { return filepath.Join(x["home"].(string), "AGENTS.md") }
	if e = os.WriteFile(file(src), []byte("Legacy notes"), 0600); e != nil {
		t.Fatal(e)
	}
	s := run("sharing", "status")
	if s["instructions"] != true || s["skills"] != false {
		t.Fatal(s)
	}
	run("sharing", "sync", "auto")
	if _, e = os.Stat(file(dst)); !os.IsNotExist(e) {
		t.Fatal("legacy approval reused")
	}
	run("sharing", "sync", run("sharing", "preview")["review"].(string))
	if _, e = os.Stat(file(dst)); e != nil {
		t.Fatal(e)
	}
	run("sharing", "instructions", "off")
	if run("sharing", "status")["instructions"] != false {
		t.Fatal("lost explicit off")
	}
}
func TestConcurrentFirstRegistration(t *testing.T) {
	setupCodXS(t)
	done := make(chan int, 2)
	for _, n := range []string{"one", "two"} {
		go func() { a := App{Out: io.Discard, Err: io.Discard}; done <- a.Run([]string{"add", n}) }()
	}
	if (<-done)+(<-done) != 0 {
		t.Fatal("registration failed")
	}
	c, e := config.Load()
	if e != nil || len(c.Profiles) != 2 || c.SharingSource() == "" || c.SharingSource() != c.DefaultProfile || c.Sharing.FirstManaged {
		t.Fatal("inconsistent first commit", e)
	}
}
