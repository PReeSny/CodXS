package cli

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSharingChild(t *testing.T) {
	if os.Getenv("CODXS_FIXTURE_RUN") != "1" {
		return
	}
	home := os.Getenv("CODEX_HOME")
	if home == "" || home != os.Getenv("CODXS_ACTIVE_HOME") || len(os.Args) != 6 || os.Args[3] != "two words" || os.Args[4] != "--no-sharing" || home != os.Args[5] {
		os.Exit(99)
	}
	switch os.Args[2] {
	case "fail":
		os.Exit(17)
	case "wait":
		if os.WriteFile("ready", nil, 0600) != nil {
			os.Exit(98)
		}
		for range 500 {
			if _, err := os.Stat("cancel"); err == nil {
				os.Exit(130)
			}
			time.Sleep(10 * time.Millisecond)
		}
		os.Exit(97)
	}
	os.Exit(0)
}

func TestRunNoSharing(t *testing.T) {
	root := setupCodXS(t)
	t.Chdir(root)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODXS_CODEX_BIN", exe)
	t.Setenv("CODXS_FIXTURE_RUN", "1")
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	// Start with an existing registry without source policy to exercise legacy inheritance.
	if e := os.MkdirAll(filepath.Join(root, "registry"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "registry", "config.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	target := run("add", "target")
	normal := run("add", "normal")
	dst := target["home"].(string)
	put := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	launch := func(p object, isolated bool, mode string) int {
		a := App{Out: io.Discard, Err: io.Discard}
		args := []string{"run", "--unmanaged"}
		if isolated {
			args = append(args, "--no-sharing")
		}
		return a.Run(append(args, "--id", p["id"].(string), "--", "-test.run=^TestSharingChild$", mode, "two words", "--no-sharing", p["home"].(string)))
	}
	digest := func() string {
		h := sha256.New()
		for _, dir := range []string{"registry", "managed"} {
			err := filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
				if e != nil || d.IsDir() {
					return e
				}
				b, e := os.ReadFile(path)
				fmt.Fprintf(h, "%s:%x\n", path, sha256.Sum256(b))
				return e
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		return fmt.Sprintf("%x", h.Sum(nil))
	}
	local := filepath.Join(dst, "config.toml")
	put(local, "[mcp_servers.mine]\ncommand='mine'\n")
	put(filepath.Join(dst, "skills", "mine", "SKILL.md"), "installed")
	shared := "[mcp_servers.docs]\nurl='https://example.invalid/shared'\n"
	put("registry/shared/config.toml", shared)
	before := digest()
	for mode, want := range map[string]int{"ok": 0, "fail": 17} {
		if code := launch(target, true, mode); code != want || digest() != before {
			t.Fatalf("%s exit=%d hashes %s %s", mode, code, before, digest())
		}
	}
	t.Log("isolated SHA256", before, digest())
	done := make(chan int, 1)
	go func() { done <- launch(target, true, "wait") }()
	for i := 0; ; i++ {
		if _, e := os.Stat("ready"); e == nil {
			break
		}
		if i == 300 {
			t.Fatal("child did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if digest() != before || launch(normal, false, "ok") != 0 {
		t.Fatal("concurrent launch")
	}
	b, e := os.ReadFile(filepath.Join(normal["home"].(string), "config.toml"))
	if e != nil || !strings.Contains(string(b), "example.invalid/shared") {
		t.Fatal("normal sharing suppressed")
	}
	afterNormal := digest()
	put("cancel", "")
	if code := <-done; code != 130 || digest() != afterNormal {
		t.Fatalf("cancel exit=%d", code)
	}
	src := normal["home"].(string)
	put(filepath.Join(src, "config.toml"), shared)
	skill := filepath.Join(src, "skills", "demo", "SKILL.md")
	put(skill, "---\nname: demo\ndescription: Demo\n---\ninitial")
	run("sharing", "source", "normal")
	put(filepath.Join(src, "AGENTS.md"), "Initial guidance")
	for _, key := range []string{"mcp", "skills", "instructions", "auto"} {
		run("sharing", key, "on")
	}
	run("sharing", "sync", run("sharing", "preview")["review"].(string))
	put(filepath.Join(src, "AGENTS.md"), "Updated guidance")
	put(skill, "---\nname: demo\ndescription: Demo\n---\nupdated")
	before = digest()
	if launch(target, true, "ok") != 0 || digest() != before {
		t.Fatal("reviewed auto sync attempted")
	}
	t.Log("reviewed SHA256", before, digest())
	if launch(target, false, "ok") != 0 {
		t.Fatal("normal launch")
	}
	b, e = os.ReadFile(filepath.Join(dst, "skills", "demo", "SKILL.md"))
	if e != nil || !strings.Contains(string(b), "updated") {
		t.Fatal("normal skill sync suppressed", e)
	}
	if b, e = os.ReadFile(filepath.Join(dst, "AGENTS.md")); e != nil || !strings.Contains(string(b), "Updated guidance") {
		t.Fatal("normal instruction sync suppressed")
	}
	if err := os.Rename(src, src+"-away"); err != nil {
		t.Fatal(err)
	}
	if launch(target, false, "ok") != 0 {
		t.Fatal("offline sharing source blocked launch")
	}
}
