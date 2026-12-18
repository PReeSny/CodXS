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
)

func TestPoliciesAreExplicitAndReversible(t *testing.T) {
	setupCodXS(t)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	const original = "sandbox_mode='danger-full-access'\napproval_policy='never'\n"
	if e := os.WriteFile(cfg, []byte(original), 0600); e != nil {
		t.Fatal(e)
	}
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	run("import", "--home", dir, "demo")
	run("default", "demo")
	if d := run("permissions"); d["permissions"] != "inherited" || d["yolo"] != "On" {
		t.Fatal(d)
	}
	run("yolo", "demo", "off")
	if d := run("effective"); d["yolo"] != "Off" || d["sandbox"] != "workspace-write" || d["approval"] != "on-request" {
		t.Fatal(d)
	}
	if d := run("effective", "demo", "--", "--no-daemon", "--sandbox=read-only"); d["sandbox"] != "read-only" || d["approval"] != "on-request" {
		t.Fatal(d)
	}
	if d := run("permissions", "demo", "custom", "read-only", "never"); d["sandbox"] != "read-only" || d["yolo"] != "Off" {
		t.Fatal(d)
	}
	invokeCodXS(t, 2, "permissions", "demo", "custom", "danger-full-access", "never")
	invokeCodXS(t, 1, "permissions", "demo", "yolo")
	run("--dry-run", "permissions", "demo", "yolo", "--confirm")
	if run("permissions")["permissions"] != "custom" {
		t.Fatal("preview wrote")
	}
	run("permissions", "demo", "yolo", "--confirm")
	if d := run("effective", "demo", "--", "-s", "read-only", "-a", "on-request"); d["yolo"] != "Off" {
		t.Fatal(d)
	}
	run("permissions", "demo", "inherited")
	if run("permissions")["yolo_source"] != "TOML" {
		t.Fatal("did not restore inheritance")
	}
	raw, e := os.ReadFile(cfg)
	if e != nil || string(raw) != original {
		t.Fatal("modified TOML")
	}
	p := config.Preferences{Permission: "standard"}
	if got := preferenceArgs(p, []string{"--no-daemon"}); !slices.Equal(got, []string{"--sandbox", "workspace-write", "--ask-for-approval", "on-request", "--no-daemon"}) {
		t.Fatal(got)
	}
	for _, v := range []string{"max", "ultra", "persistent"} {
		if run("effort", "demo", v)["effort"] != v {
			t.Fatal(v)
		}
	}
}

func TestCollectiveUnavailable(t *testing.T) {
	setupCodXS(t)
	invokeCodXS(t, 0, "add", "demo")
	for _, op := range []string{"limits", "identity"} {
		var buf bytes.Buffer
		a := App{Out: &buf, Err: &bytes.Buffer{}}
		if a.Run([]string{"--json", op, "--all"}) != 0 {
			t.Fatal(op)
		}
		var v struct {
			Partial bool
			Data    struct{ Failed []string }
		}
		if json.Unmarshal(buf.Bytes(), &v) != nil || !v.Partial || !slices.Equal(v.Data.Failed, []string{"demo"}) {
			t.Fatal(buf.String())
		}
	}
}

func TestCanonicalHelpAndAliases(t *testing.T) {
	setupCodXS(t)
	var out bytes.Buffer
	a := App{Out: &out, Err: &out}
	if a.Run([]string{"--help"}) != 0 {
		t.Fatal("help failed")
	}
	for _, section := range []string{"Quick start", "Accounts and workspaces", "Launch and execution", "Models and permissions", "Usage and limits", "Shared resources", "Advanced and maintenance", "on --confirm"} {
		if !strings.Contains(out.String(), section) {
			t.Fatal(section)
		}
	}
	_, main, ok := strings.Cut(out.String(), "Quick start")
	if !ok {
		t.Fatal("quick start missing")
	}
	main, _, _ = strings.Cut(main, "Advanced and maintenance")
	for _, name := range []string{"daemon", "dashboard", "session init", "--monitor", "bind NAME", "catalog", "mcp create", "skills edit"} {
		if strings.Contains(main, name) {
			t.Fatal("technical entry in primary help", name)
		}
	}
	caps := invokeCodXS(t, 0, "capabilities")
	if caps["authorization"].(object)["legacy_yolo"] != "yolo NAME on --confirm" {
		t.Fatal("authorization discovery")
	}
	invokeCodXS(t, 0, "add", "test")
	for _, args := range [][]string{{"yolo", "test", "on"}, {"permissions", "test", "yolo"}} {
		out.Reset()
		if a.Run(args) != 1 || !strings.Contains(out.String(), "confirmation_required") {
			t.Fatal(args, out.String())
		}
	}
	d := invokeCodXS(t, 0, "yolo", "test", "on", "--confirm")
	if d["changed"] != true || d["yolo"] != true || d["model"] != "" || d["effort"] != "" {
		t.Fatal("legacy response", d)
	}
	if invokeCodXS(t, 0, "permissions", "test")["permissions"] != "yolo" {
		t.Fatal("different policy")
	}
	for _, arg := range []string{"ls", "list"} {
		out.Reset()
		if a.Run([]string{arg}) != 0 || !strings.Contains(out.String(), "test") {
			t.Fatal(arg)
		}
	}
}
