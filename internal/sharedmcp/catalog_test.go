package sharedmcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogPreservesOtherTables(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	base := "# top\n[unrelated]\nvalue = 42 # keep\n[mcp_servers.local]\ncommand = 'test'\n"
	if err := os.WriteFile(p, []byte(base), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][2]string{{"create", "https://example.org/mcp"}, {"edit", "https://example.org/other"}, {"drop", ""}, {"create", `["test","--arg"]`}, {"edit", `["helper"]`}, {"drop", ""}} {
		if err := Change(p, tc[0], "docs.v2", tc[1], false); err != nil {
			t.Fatal(tc, err)
		}
		b, _ := os.ReadFile(p)
		if !strings.HasPrefix(string(b), base) {
			t.Fatal("lost original TOML")
		}
	}
	if Change(p, "create", "local", "https://example.org", false) == nil || Change(p, "create", "bad", "https://user:pass@example.org", false) == nil {
		t.Fatal("invalid catalog accepted")
	}
}
