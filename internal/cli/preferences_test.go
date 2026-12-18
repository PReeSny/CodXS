package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestProfilePreferences(t *testing.T) {
	setupCodXS(t)
	home := t.TempDir()
	file := filepath.Join(home, "config.toml")
	const original = "model = 'external'\n"
	if err := os.WriteFile(file, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	invokeCodXS(t, 0, "add", "first")
	invokeCodXS(t, 0, "import", "--home", home, "second")
	invokeCodXS(t, 0, "model", "first", "alpha")
	invokeCodXS(t, 0, "model", "second", "beta")
	invokeCodXS(t, 0, "effort", "second", "high")
	invokeCodXS(t, 1, "model", "missing", "alpha")
	invokeCodXS(t, 2, "model", "second", "--bad")
	invokeCodXS(t, 2, "effort", "second", "invalid")
	if invokeCodXS(t, 0, "--dry-run", "model", "second", "--clear")["model"] != "" {
		t.Fatal("preview")
	}
	invokeCodXS(t, 0, "rename", "second", "third")
	if p := invokeCodXS(t, 0, "model", "third"); p["model"] != "beta" || p["effort"] != "high" {
		t.Fatal(p)
	}
	if p := invokeCodXS(t, 0, "effort", "first"); p["model"] != "alpha" || p["effort"] != "" {
		t.Fatal(p)
	}
	invokeCodXS(t, 0, "effort", "third", "--clear")
	invokeCodXS(t, 0, "model", "third", "--clear")
	if p := invokeCodXS(t, 0, "show", "third"); p["model"] != "" || p["effort"] != "" {
		t.Fatal(p)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != original {
		t.Fatal("external config changed")
	}
}

func TestPreferenceArgs(t *testing.T) {
	p := config.Preferences{Model: "alpha", Effort: "high"}
	const effort = `model_reasoning_effort="high"`
	for _, tc := range []struct{ in, want []string }{
		{[]string{"exec", "task"}, []string{"--model", "alpha", "-c", effort, "exec", "task"}},
		{[]string{"--model=beta"}, []string{"-c", effort, "--model=beta"}},
		{[]string{"-mfoo", "--config=model_reasoning_effort=low"}, []string{"-mfoo", "--config=model_reasoning_effort=low"}},
		{[]string{"-c", "model=foo"}, []string{"-c", effort, "-c", "model=foo"}},
		{[]string{"--", "-m"}, []string{"--model", "alpha", "-c", effort, "--", "-m"}},
		{[]string{"login"}, []string{"login"}},
	} {
		if got := preferenceArgs(p, tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("got %q want %q", got, tc.want)
		}
		if got := preferenceArgs(config.Preferences{}, tc.in); !slices.Equal(got, tc.in) {
			t.Fatal(got)
		}
	}
	got := managedRemoteArgs("endpoint", codexRunArgs("root", preferenceArgs(p, nil)))
	if !slices.Equal(got[4:], []string{"--cd", "root", "--model", "alpha", "-c", effort}) {
		t.Fatal(got)
	}
}

func TestYOLOIsolation(t *testing.T) {
	setupCodXS(t)
	invokeCodXS(t, 0, "add", "one")
	invokeCodXS(t, 0, "add", "two")
	invokeCodXS(t, 2, "yolo", "one", "true")
	invokeCodXS(t, 1, "yolo", "missing", "on", "--confirm")
	for _, args := range [][]string{{"yolo", "one", "on"}, {"--dry-run", "yolo", "one", "on"}, {"permissions", "one", "yolo"}, {"yolo", "one", "on", "--yes"}} {
		invokeCodXS(t, 1, args...)
		if invokeCodXS(t, 0, "show", "one")["yolo"] != false {
			t.Fatal("unauthorized change")
		}
	}
	invokeCodXS(t, 0, "--dry-run", "yolo", "one", "on", "--confirm")
	if invokeCodXS(t, 0, "yolo", "one")["yolo"] != false {
		t.Fatal("preview wrote")
	}
	invokeCodXS(t, 0, "yolo", "one", "on", "--confirm")
	invokeCodXS(t, 0, "model", "one", "alpha")
	invokeCodXS(t, 0, "rename", "one", "new")
	if invokeCodXS(t, 0, "show", "new")["yolo"] != true || invokeCodXS(t, 0, "show", "two")["yolo"] != false {
		t.Fatal("profile isolation")
	}
	for _, v := range []string{"off", "--clear"} {
		invokeCodXS(t, 0, "yolo", "new", v)
		if invokeCodXS(t, 0, "yolo", "new")["yolo"] != false {
			t.Fatal(v)
		}
	}
	p := config.Preferences{YOLO: true}
	const flag = "--dangerously-bypass-approvals-and-sandbox"
	if got := preferenceArgs(p, nil); !slices.Equal(got, []string{flag}) {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"--sandbox=read-only"}, {"-s", "workspace-write"}, {"-aon-request"}, {"--approve-for-me"}, {"-c", "approval_policy=never"}, {"--config=permissions.x=1"}, {"--profile=test"}, {"login"}, {"mcp", "list"}, {flag}} {
		if !slices.Equal(preferenceArgs(p, args), args) {
			t.Fatal(args)
		}
	}
}
