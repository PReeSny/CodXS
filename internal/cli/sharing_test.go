package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSourceReviewAndIsolation(t *testing.T) {
	root := setupCodXS(t)
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	source := run("add", "source")
	target := run("add", "target")
	ext := filepath.Join(root, "external")
	if e := os.Mkdir(ext, 0700); e != nil {
		t.Fatal(e)
	}
	run("import", "--home", ext, "reference")
	put := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	src := source["home"].(string)
	dst := target["home"].(string)
	sk := filepath.Join("skills", "demo", "SKILL.md")
	put(filepath.Join(src, sk), "---\nname: demo\ndescription: Demo\n---\ninitial")
	put(filepath.Join(src, "skills", "workflow-orchestration", "SKILL.md"), "---\nname: workflow-orchestration\ndescription: skip\n---\nignore")
	file := filepath.Join(src, "config.toml")
	base := "model='private'\n[mcp_servers.docs]\nurl='https://example.org/v1'\n[mcp_servers.bad]\ncommand='demo'\nenv={ KEY='PRIVATE_MARKER' }\n"
	put(file, base)
	put(filepath.Join(src, "auth.json"), "PRIVATE_MARKER")
	out := filepath.Join(dst, "config.toml")
	put(out, "model='mine'\n")
	run("workspace", "group", "source", "Studio")
	run("workspace", "group", "target", "Studio")
	run("workspace", "start-dir", "target", root)
	run("workspace", "default", "target")
	if d := run("workspace", "select", "target"); d["id"] != target["id"] || d["default"] != true || !sameTestDir(d["start_dir"].(string), root) {
		t.Fatalf("unexpected selection %v, want start directory %q", d, root)
	}
	invokeCodXS(t, 1, "workspace", "select", "missing")
	if run("sharing", "status")["source_id"] != source["id"] {
		t.Fatal("first registration")
	}
	run("sharing", "source", "source")
	run("sharing", "mcp", "on")
	run("sharing", "skills", "on")
	run("sharing", "auto", "on")
	preview := run("sharing", "preview")
	if len(preview["added"].([]any)) != 2 || len(preview["incompatible"].([]any)) != 2 || read(out) != "model='mine'\n" {
		t.Fatal(preview)
	}
	run("sharing", "auto", "off")
	invokeCodXS(t, 1, "sharing", "sync", preview["review"].(string))
	run("sharing", "auto", "on")
	put(file, strings.Replace(base, "v1", "v2", 1))
	invokeCodXS(t, 1, "sharing", "sync", preview["review"].(string))
	hash := run("sharing", "preview")["review"].(string)
	run("--dry-run", "sharing", "sync", hash)
	if read(out) != "model='mine'\n" {
		t.Fatal("preview wrote")
	}
	d := run("sharing", "sync", hash)
	if d["approved"] != true || d["last_sync"] == "" || d["source_id"] != source["id"] {
		t.Fatal(d)
	}
	if !strings.HasPrefix(read(out), "model='mine'\n") || !strings.Contains(read(out), "example.org/v2") || strings.Contains(read(out), "PRIVATE_MARKER") || read(filepath.Join(dst, sk)) != read(filepath.Join(src, sk)) {
		t.Fatal("bad projection")
	}
	if entries, _ := os.ReadDir(ext); len(entries) != 0 {
		t.Fatal("wrote external")
	}
	if _, e := os.Stat(filepath.Join(dst, "auth.json")); !os.IsNotExist(e) {
		t.Fatal("auth copied")
	}
	put(file, strings.Replace(base, "v1", "v3", 1))
	put(filepath.Join(src, sk), read(filepath.Join(src, sk))+" updated")
	run("sharing", "sync", "auto")
	if !strings.Contains(read(out), "example.org/v3") || !strings.Contains(read(filepath.Join(dst, sk)), "updated") {
		t.Fatal("auto sync")
	}
	put(filepath.Join(dst, sk), "local changes")
	put(file, "model='private'\n")
	d = run("sharing", "sync", "auto")
	if len(d["pending"].([]any)) != 1 || !strings.Contains(read(out), "example.org/v3") || read(filepath.Join(dst, sk)) != "local changes" {
		t.Fatal("lost local resources")
	}
	run("rename", "source", "renamed")
	if run("sharing", "status")["source"] != "renamed" || run("workspace", "select", "target")["default"] != true {
		t.Fatal("source not stable")
	}
	run("sharing", "source", "target")
	run("sharing", "sync", "auto")
	if run("sharing", "status")["approved"] != false {
		t.Fatal("source switch")
	}
}

func TestEmailModes(t *testing.T) {
	setupCodXS(t)
	for _, mode := range []string{"masked", "full", "hidden"} {
		if invokeCodXS(t, 0, "settings", "email", mode)["email"] != mode {
			t.Fatal(mode)
		}
	}
	invokeCodXS(t, 1, "settings", "email", "invalid")
}

func TestReviewedCatalogConflictAndRollback(t *testing.T) {
	setupCodXS(t)
	src := invokeCodXS(t, 0, "add", "parent")["home"].(string)
	dest := invokeCodXS(t, 0, "add", "child")["home"].(string)
	invokeCodXS(t, 0, "catalog", "create", "docs", "https://example.org/original")
	file := filepath.Join(src, "config.toml")
	if e := os.WriteFile(file, []byte("[mcp_servers.docs]\nurl='https://example.org/replacement'\n"), 0600); e != nil {
		t.Fatal(e)
	}
	invokeCodXS(t, 0, "sharing", "source", "parent")
	invokeCodXS(t, 0, "sharing", "mcp", "on")
	preview := invokeCodXS(t, 0, "sharing", "preview")
	proof := preview["review"].(string)
	check := func(value string) {
		b, e := os.ReadFile(filepath.Join(dest, "config.toml"))
		if e != nil || !strings.Contains(string(b), value) {
			t.Fatal(value, e)
		}
	}
	if len(preview["conflicts"].([]any)) != 1 {
		t.Fatal("missing conflict")
	}
	invokeCodXS(t, 0, "sharing", "sync", proof)
	check("original")
	invokeCodXS(t, 0, "sharing", "sync", proof, "--prefer-source")
	check("replacement")
	invokeCodXS(t, 0, "catalog", "rollback")
	check("original")
	invokeCodXS(t, 0, "sharing", "auto", "on")
	invokeCodXS(t, 0, "sharing", "sync", "auto")
	check("original")
	if invokeCodXS(t, 0, "sharing", "status")["approved"] != false {
		t.Fatal("rollback re-applied")
	}
}

func TestManagedExclusionSurvivesRename(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	src := run("add", "origin")["home"].(string)
	dst := run("add", "first")["home"].(string)
	other := run("add", "second")["home"].(string)
	write := func(version string) {
		if err := os.WriteFile(filepath.Join(src, "config.toml"), []byte("[mcp_servers.docs]\nurl='https://example.org/"+version+"'\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(home string) string {
		b, e := os.ReadFile(filepath.Join(home, "config.toml"))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	write("v1")
	run("sharing", "source", "origin")
	run("sharing", "mcp", "on")
	run("sharing", "auto", "on")
	preview := func() string { return run("sharing", "preview")["review"].(string) }
	run("sharing", "sync", preview())
	before := read(dst)
	write("v2")
	digest := preview()
	if run("sharing", "recipient", "first", "off")["approved"] != false {
		t.Fatal("approval persisted")
	}
	invokeCodXS(t, 1, "sharing", "sync", digest)
	run("sharing", "sync", "auto")
	if read(dst) != before || !strings.Contains(read(other), "v2") {
		t.Fatal("automatic exclusion")
	}
	invokeCodXS(t, 1, "sharing", "recipient", "origin", "off")
	run("rename", "first", "renamed")
	plan := run("sharing", "preview")
	if plan["excluded"].([]any)[0] != "renamed" {
		t.Fatal(plan)
	}
	run("sharing", "sync", plan["review"].(string))
	write("v3")
	run("sharing", "sync", "auto")
	// A legacy per-server change must not project a newer catalog into an excluded home.
	run("mcp", "include", "renamed", "docs")
	invokeCodXS(t, 1, "mcp", "sync", "renamed")
	if read(dst) != before || !strings.Contains(read(other), "v3") {
		t.Fatal("exclusion violated")
	}
	run("sharing", "recipient", "renamed", "on")
	run("sharing", "sync", preview())
	if !strings.Contains(read(dst), "v3") {
		t.Fatal("not restored")
	}
}

func TestDoctorSharingScopeAndBlockIntegrity(t *testing.T) {
	root := setupCodXS(t)
	t.Setenv("CODXS_CODEX_BIN", filepath.Join(root, "missing.exe"))
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	add := func(name string) string { return filepath.Join(run("add", name)["home"].(string), "config.toml") }
	good := add("green")
	bad := add("amber")
	run("catalog", "create", "docs", "https://example.org")
	run("sharing", "enabled", "on")
	src := add("writer")
	off := add("paused")
	run("sharing", "source", "writer")
	run("sharing", "mcp", "on")
	run("sharing", "auto", "on")
	run("sharing", "recipient", "paused", "off")
	read := func(path string) string {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	original := read(bad)
	const end = "# <<< codxs shared MCP servers"
	damaged := strings.Replace(original, end, "\n[tui]\nscreen_reader_mode=false\n[projects.demo]\ntrust_level='trusted'\n"+end, 1)
	if damaged == original {
		t.Fatal("missing managed block")
	}
	put := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(bad, damaged)
	before := read(src)
	preview := run("sharing", "preview")
	for key, want := range map[string][]any{
		"failed": {"amber"}, "pending": {"amber"}, "targets": {}, "excluded": {"paused"}, "recipients": {},
	} {
		if !reflect.DeepEqual(preview[key], want) {
			t.Fatal(key, preview[key])
		}
	}
	profiles := preview["profiles"].(map[string]any)
	if len(profiles) != 2 || profiles["amber"].(map[string]any)["error"] != "mcp_unavailable" || profiles["green"].(map[string]any)["changed"] != false || preview["approved"] != false || preview["auto"] != true {
		t.Fatal(preview)
	}
	run("sharing", "sync", "auto")
	doctor := func() string {
		var log strings.Builder
		app := App{Out: &log, Err: &log}
		app.cmdDoctor(nil)
		return log.String()
	}
	log := doctor()
	if strings.Contains(log, "out of sync") || !strings.Contains(log, "writer: shared MCP source") || !strings.Contains(log, "green: shared MCP configuration synchronized") || !strings.Contains(log, "amber: shared MCP sync check: invalid managed MCP block") {
		t.Fatal(log)
	}
	if read(src) != before || read(bad) != damaged || read(good) != original || strings.Contains(read(off), end) {
		t.Fatal("unexpected profile change")
	}
	run("sharing", "recipient", "paused", "on")
	if got := run("sharing", "preview")["targets"]; !reflect.DeepEqual(got, []any{"paused"}) {
		t.Fatal(got)
	}
	if log := doctor(); !strings.Contains(log, "paused: shared MCP configuration is out of sync; run codxs sharing preview") {
		t.Fatal(log)
	}
	put(src, damaged)
	if !strings.Contains(doctor(), "[FAIL] writer: shared MCP") {
		t.Fatal("invalid source block ignored")
	}
}
