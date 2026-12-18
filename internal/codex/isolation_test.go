package codex

import (
	"strings"
	"testing"
)

func TestProfileEnvironment(t *testing.T) {
	got := strings.Join(EnvWithCodexHome([]string{"CODEX_HOME=wrong", "OPENAI_API_KEY=wrong", "CODXS_APP_SERVER_TOKEN=wrong", "CODXS_MANAGED_REMOTE=wrong", "CODXS_ACTIVE_HOME=wrong", "CODEX_API_KEY=wrong", "PATH=preserve"}, "right"), "|")
	if strings.Contains(got, "wrong") || !strings.Contains(got, "PATH=preserve") || !strings.Contains(got, "CODEX_HOME=right") {
		t.Fatal("environment contamination")
	}
}
