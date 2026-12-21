package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestD05ReviewSurvivesLegacySync(t *testing.T) {
	for _, test := range []string{"blank", "personal", "missing-source", "toggle"} {
		t.Run(test, func(t *testing.T) {
			setupCodXS(t)
			run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
			src := run("add", "src")
			dst := run("add", "dst")["home"].(string)
			reg, e := config.ConfigPath()
			if e != nil {
				t.Fatal(e)
			}
			b, e := os.ReadFile(reg)
			if e != nil {
				t.Fatal(e)
			}
			var c object
			if e = json.Unmarshal(b, &c); e != nil {
				t.Fatal(e)
			}
			c["sharing"] = object{"SourceID": src["id"], "Auto": true, "Approved": true, "MCP": true, "Skills": false, "Status": "In sync"}
			b, e = json.Marshal(c)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(reg, b, 0600); e != nil {
				t.Fatal(e)
			}
			const doc = "AGENTS.md"
			const note = "Minhas regras\r\nFinal"
			if test == "personal" {
				putResource(t, dst, doc, note)
			}
			if test != "missing-source" {
				putResource(t, src["home"].(string), doc, "Rule")
			}
			review := func() object { return run("sharing", "sync", run("sharing", "preview")["review"].(string)) }
			if test == "toggle" {
				run("sharing", "instructions", "off")
				review()
				run("sharing", "instructions", "on")
			}
			for _, args := range [][]string{{"status"}, {"sync", "auto"}, {"sync", "auto"}, {"status"}} {
				var buf bytes.Buffer
				app := App{Out: &buf, Err: &buf}
				if app.Run(append([]string{"--json", "sharing"}, args...)) != 0 {
					t.Fatal(buf.String())
				}
				var response object
				if e := json.Unmarshal(buf.Bytes(), &response); e != nil {
					t.Fatal(e)
				}
				d := response["data"].(object)
				if response["partial"] != true || d["status"] == "In sync" || d["status"] == "Updated" || d["skills"] != false || d["mcp"] != true {
					t.Errorf("%v status=%v partial=%v", args, d["status"], response["partial"])
				}
				b, e = os.ReadFile(filepath.Join(dst, doc))
				if test == "personal" && string(b) != note || test != "personal" && !os.IsNotExist(e) {
					t.Fatal("unreviewed write")
				}
			}
			if test == "missing-source" {
				putResource(t, src["home"].(string), doc, "Rule")
			}
			if test == "personal" {
				run("sharing", "sync", run("sharing", "preview")["review"].(string), "--prepend-instructions", "dst")
			}
			review()
			final := run("sharing", "sync", "auto")
			b, e = os.ReadFile(filepath.Join(dst, doc))
			if e != nil || !strings.Contains(string(b), "Rule") || test == "personal" && !strings.HasSuffix(string(b), note) || final["status"] == "Review required" || final["skills"] != false {
				t.Fatal("review did not converge", final["status"], e)
			}
		})
	}
}
