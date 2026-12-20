package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestGlobalInstructions(t *testing.T) {
	root := setupCodXS(t)
	run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
	file := func(home string) string { return filepath.Join(home, "AGENTS.md") }
	put := func(path, text string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	review := func() string { return run("sharing", "preview")["review"].(string) }
	apply := func(args ...string) object { return run(append([]string{"sharing", "sync", review()}, args...)...) }
	auto := func() object { return run("sharing", "sync", "auto") }
	state := func(n string) string {
		return run("sharing", "preview")["profiles"].(object)[n].(object)["instructions"].(object)["state"].(string)
	}
	if run("sharing", "status")["instructions"] != false {
		t.Fatal("default")
	}
	src := file(run("add", "origin")["home"].(string))
	dst := file(run("add", "target")["home"].(string))
	excluded := file(run("add", "excluded")["home"].(string))
	external := filepath.Join(root, "outside")
	if e := os.Mkdir(external, 0700); e != nil {
		t.Fatal(e)
	}
	run("import", "--home", external, "reference")
	run("sharing", "source", "origin")
	run("sharing", "recipient", "excluded", "off")
	run("sharing", "instructions", "on")
	run("sharing", "auto", "on")
	if state("target") != "Unavailable" {
		t.Fatal("missing source")
	}
	const local = "Personal notes\r\n  \n"
	const first = "PRIVATE_MARKER café\nline two\n"
	put(src, "\ufeff"+first)
	put(dst, "\ufeff"+local)
	put(filepath.Join(external, "AGENTS.override.md"), "Local priority")
	invokeCodXS(t, 1, "sharing", "sync", "auto")
	stale := review()
	put(dst, "\ufeff"+local+"!")
	invokeCodXS(t, 1, "sharing", "sync", stale)
	if state("target") != "Conflict" {
		t.Fatal("unmanaged text requires a decision")
	}
	apply("--prepend-instructions", "target")
	apply()
	before := read(dst)
	if !strings.HasPrefix(before, "\ufeff<!-- codxs:instructions:start -->\r\n"+first) || !strings.HasSuffix(before, local+"!") || read(src) != "\ufeff"+first {
		t.Fatal("byte preservation")
	}
	info, _ := os.Stat(dst)
	auto()
	after, _ := os.Stat(dst)
	if !os.SameFile(info, after) || state("target") != "No changes" {
		t.Fatal("not idempotent")
	}
	for _, f := range []string{excluded, file(external)} {
		if _, e := os.Stat(f); !os.IsNotExist(e) {
			t.Fatal("scope")
		}
	}
	run("sharing", "recipient", "reference", "on")
	invokeCodXS(t, 1, "sharing", "sync", "auto")
	apply()
	if run("sharing", "preview")["profiles"].(object)["reference"].(object)["instructions"].(object)["override"] != true {
		t.Fatal("override")
	}
	put(dst, before+"later")
	put(src, "second")
	fresh := file(run("add", "fresh")["home"].(string))
	auto()
	if !strings.Contains(read(fresh), "second") || !strings.Contains(read(dst), "second") || !strings.HasSuffix(read(dst), "!later") || strings.Contains(read(file(external)), "second") {
		t.Fatal("automatic scope")
	}
	apply()
	if !strings.Contains(read(file(external)), "second") {
		t.Fatal("external review")
	}
	manual := strings.Replace(read(dst), "second", "local edit", 1)
	put(dst, manual+"old")
	stale = review()
	put(dst, manual)
	invokeCodXS(t, 1, "sharing", "sync", stale, "--restore-instructions", "target")
	if read(dst) != manual {
		t.Fatal("accepted stale resolution")
	}
	put(src, "third")
	apply("--keep-instructions", "target")
	auto()
	apply()
	auto()
	if state("target") != "Conflict" || read(dst) != manual || !strings.Contains(read(fresh), "third") {
		t.Fatal("conflict isolation")
	}
	apply("--restore-instructions", "target")
	if !strings.Contains(read(dst), "third") {
		t.Fatal("restore")
	}
	put(dst, read(dst)+"after")
	apply("--rollback-instructions", "target")
	auto()
	if read(dst) != manual+"after" {
		t.Fatal("rollback")
	}
	run("sharing", "instructions", "off")
	apply("--remove-instructions", "target")
	if read(dst) != "\ufeff"+local+"!laterafter" {
		t.Fatal("remove")
	}
	apply("--rollback-instructions", "target")
	if read(dst) != manual+"after" {
		t.Fatal("undo removal")
	}
	run("sharing", "instructions", "on")
	apply("--restore-instructions", "target")
	apply()
	last := read(dst)
	run("remove", "fresh")
	put(src, "fourth")
	auto()
	if !strings.Contains(read(fresh), "third") {
		t.Fatal("removed registration changed")
	}
	last = read(dst)
	for _, bad := range []string{"", "  ", "api_key = fictitious", "\xff", last} {
		put(src, bad)
		auto()
		if read(dst) != last {
			t.Fatal("unsafe propagation")
		}
	}
	if e := os.Remove(src); e != nil {
		t.Fatal(e)
	}
	auto()
	if read(dst) != last {
		t.Fatal("source deletion")
	}
	run("sharing", "source", "target")
	if run("sharing", "preview")["instruction_source"].(object)["state"] != "Conflict" {
		t.Fatal("source cycle")
	}
	if e := config.Update(func(c *config.Config) error { c.Sharing = &config.Sharing{MCP: true, Approved: true}; return nil }); e != nil {
		t.Fatal(e)
	}
	if run("sharing", "status")["instructions"] != false {
		t.Fatal("legacy policy")
	}
}

func TestInstructionDirectoryChange(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
	src := run("add", "source")["home"].(string)
	dst := run("add", "peer")["home"].(string)
	good := run("add", "healthy")["home"].(string)
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(src, "AGENTS.md"), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("First version")
	run("sharing", "source", "source")
	run("sharing", "instructions", "on")
	run("sharing", "auto", "on")
	run("sharing", "sync", run("sharing", "preview")["review"].(string))
	write("Second version")
	digest := run("sharing", "preview")["review"].(string)
	if e := os.Rename(dst, dst+"-away"); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(dst, 0700); e != nil {
		t.Fatal(e)
	}
	invokeCodXS(t, 1, "sharing", "sync", digest)
	run("sharing", "sync", "auto")
	if _, e := os.Stat(filepath.Join(dst, "AGENTS.md")); !os.IsNotExist(e) {
		t.Fatal("replaced directory written")
	}
	if b, e := os.ReadFile(filepath.Join(good, "AGENTS.md")); e != nil || !strings.Contains(string(b), "Second version") {
		t.Fatal("healthy peer blocked")
	}
	if e := os.Rename(src, src+"-away"); e != nil {
		t.Fatal(e)
	}
	c, e := config.LoadAvailable()
	if e != nil || c.Profiles["healthy"].CodexHome != good || c.SharingSource() != "" {
		t.Fatal("unavailable source blocked launch", e)
	}
	if e = (&App{}).preflight(c, "healthy", c.Profiles["healthy"]); e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(dst, dst+"-replacement"); e != nil {
		t.Fatal(e)
	}
	for _, dir := range []string{src, dst} {
		if e = os.Rename(dir+"-away", dir); e != nil {
			t.Fatal(e)
		}
	}
	if c, e = config.Load(); e != nil || len(c.Profiles) != 3 {
		t.Fatal("lost offline registrations")
	}
}

func TestConcurrentInstructionReview(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { return invokeCodXS(t, 0, args...) }
	src := run("add", "source")["home"].(string)
	dst := run("add", "target")["home"].(string)
	if e := os.WriteFile(filepath.Join(src, "AGENTS.md"), []byte("Concurrent update"), 0600); e != nil {
		t.Fatal(e)
	}
	run("sharing", "source", "source")
	run("sharing", "instructions", "on")
	catalog, e := config.SharedCodexHome()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(catalog, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(catalog, "catalog.json"), []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	token := run("sharing", "preview")["review"].(string)
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			a := App{Out: io.Discard, Err: io.Discard}
			codes <- a.Run([]string{"--json", "sharing", "sync", token})
		}()
	}
	if (<-codes)+(<-codes) != 1 {
		t.Fatal("exactly one reviewed write expected")
	}
	if b, e := os.ReadFile(filepath.Join(dst, "AGENTS.md")); e != nil || strings.Count(string(b), "Concurrent update") != 1 {
		t.Fatal("unexpected content")
	}
}

func TestAdoptionSurvivesSourceChanges(t *testing.T) {
	setupCodXS(t)
	run := func(args ...string) object { t.Helper(); return invokeCodXS(t, 0, args...) }
	add := func(name string) string { return filepath.Join(run("add", name)["home"].(string), "AGENTS.md") }
	source, first, second, blank := add("source"), add("first"), add("second"), add("blank")
	put := func(path, body string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	const initial = "\ufeffPRIVATE_MARKER\r\nUse examples.\r\n"
	for _, path := range []string{source, first, second} {
		put(path, initial)
	}
	run("sharing", "source", "source")
	run("sharing", "instructions", "on")
	run("sharing", "auto", "on")
	preview := func() object { return run("sharing", "preview") }
	token := func() string { return preview()["review"].(string) }
	details := func(plan object, name string) object {
		return plan["profiles"].(object)[name].(object)["instructions"].(object)
	}
	check := func(plan object, exact bool) {
		t.Helper()
		for _, name := range []string{"first", "second"} {
			d := details(plan, name)
			if d["state"] != "Conflict" || (d["adopt"] == true) != exact {
				t.Fatal("unsafe adoption state", name, d["state"])
			}
		}
		if read(first) != initial || read(second) != initial {
			t.Fatal("unreviewed write")
		}
	}
	original := token()
	check(preview(), true)
	put(source, "Different guidance")
	check(preview(), false)
	invokeCodXS(t, 1, "sharing", "sync", original, "--adopt-instructions", "first")
	put(source, initial)
	check(run("sharing", "sync", token()), true)
	invokeCodXS(t, 2, "sharing", "sync", "auto", "--adopt-instructions", "first")
	invokeCodXS(t, 1, "sharing", "sync", token(), "--prepend-instructions", "first")
	for _, next := range []string{initial + "More.\r\n", "Use examples.", "Entirely different.", "Different again."} {
		put(source, next)
		check(preview(), false)
		check(run("sharing", "sync", "auto"), false)
		check(run("sharing", "sync", token(), "--prefer-source"), false)
		invokeCodXS(t, 1, "sharing", "sync", token(), "--adopt-instructions", "first")
		if !strings.Contains(read(blank), strings.TrimPrefix(next, "\ufeff")) {
			t.Fatal("other recipient blocked")
		}
	}
	put(source, initial)
	review := token()
	run("--dry-run", "sharing", "sync", review, "--adopt-instructions", "first")
	check(preview(), true)
	put(first, initial+"Personal")
	invokeCodXS(t, 1, "sharing", "sync", review, "--adopt-instructions", "first")
	put(first, initial)
	run("sharing", "sync", token(), "--adopt-instructions", "first")
	run("sharing", "instructions", "off")
	for _, verb := range []string{"--adopt-instructions", "--restore-instructions", "--prepend-instructions"} {
		invokeCodXS(t, 1, "sharing", "sync", token(), verb, "second")
	}
	run("sharing", "instructions", "on")
	checkAfter := run("sharing", "sync", token())
	if checkAfter["approved"] != true || len(checkAfter["pending"].([]any)) != 1 {
		t.Fatal("pending recipient lost")
	}
	if strings.Count(read(first), "PRIVATE_MARKER") != 1 || !strings.HasPrefix(read(first), "\ufeff<!-- codxs:instructions:start -->\r\n") || read(source) != initial || read(second) != initial {
		t.Fatal("incorrect adoption")
	}
	invokeCodXS(t, 1, "sharing", "sync", token(), "--adopt-instructions", "first")
	info, _ := os.Stat(first)
	run("sharing", "sync", "auto")
	after, _ := os.Stat(first)
	if !os.SameFile(info, after) {
		t.Fatal("idempotent sync rewrote adopted file")
	}
	const notes = "Notes after adoption.\n"
	put(first, read(first)+notes)
	run("sharing", "sync", token(), "--rollback-instructions", "first")
	if read(first) != initial+notes {
		t.Fatal("undo lost prior content or later notes")
	}
	run("sharing", "sync", token(), "--adopt-instructions", "second")
	put(second, read(second)+notes)
	put(source, "Revised.")
	run("sharing", "sync", "auto")
	if read(first) != initial+notes || !strings.HasSuffix(read(second), notes) || !strings.Contains(read(second), "Revised.") || strings.Contains(read(second), "PRIVATE_MARKER") {
		t.Fatal("automatic sync after adoption")
	}
}
