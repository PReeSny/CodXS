package sharedmcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	"golang.org/x/sys/windows"
)

func instructionHome(t testing.TB) config.Profile {
	t.Helper()
	p := config.NewProfile(t.TempDir(), "")
	var e error
	p.Identity, e = config.DirectoryID(p.CodexHome)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func guidance(t testing.TB, path, body string) {
	t.Helper()
	if e := os.WriteFile(path, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestInstructionBoundaries(t *testing.T) {
	root := t.TempDir()
	src, dst := instructionHome(t), instructionHome(t)
	path := filepath.Join(dst.CodexHome, "AGENTS.md")
	source := filepath.Join(src.CodexHome, "AGENTS.md")
	guidance(t, source, "Shared text")
	block := startInstructions + "\nShared text\n" + endInstructions + "\n"
	for _, raw := range []string{block + block, startInstructions + "\n" + block + endInstructions + "\n", startInstructions, endInstructions, "local\n" + block, "\xff\xfe", "\x00", "Shared text", "intro\r\nShared text\r\nmore", block} {
		guidance(t, path, raw)
		ip := ReadInstructions(src).Plan(root, dst, false, "")
		if ip.State != "Conflict" || ip.Changed() || ip.Restore || ip.Remove {
			t.Fatal("ambiguous document accepted")
		}
	}
	guidance(t, path, "")
	p := ReadInstructions(src).Plan(root, dst, false, "")
	if p.State != "Add" || p.output != block {
		t.Fatal("empty destination")
	}
	guidance(t, path, "local")
	if p.Apply() == nil {
		t.Fatal("stale destination accepted")
	}
	p = ReadInstructions(src).Plan(root, dst, false, "prepend")
	if !p.Changed() {
		t.Fatal("expected reviewed prepend")
	}
	guidance(t, source, "changed")
	if p.Apply() == nil {
		t.Fatal("stale source accepted")
	}
	before := ReadInstructions(src).Plan(root, dst, false, "prepend")
	if e := os.Mkdir(filepath.Join(dst.CodexHome, ".git"), 0700); e != nil {
		t.Fatal(e)
	}
	if before.Apply() == nil || ReadInstructions(dst).State == "Ready" {
		t.Fatal("wrote project")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "local" {
		t.Fatal("local edits lost")
	}
}

func TestInstructionPathGuards(t *testing.T) {
	root := t.TempDir()
	src, dst := instructionHome(t), instructionHome(t)
	path := filepath.Join(dst.CodexHome, "AGENTS.md")
	guidance(t, filepath.Join(src.CodexHome, "AGENTS.md"), "Shared text")
	guidance(t, path, "private")
	s := ReadInstructions(src)
	p := s.Plan(root, dst, false, "prepend")
	if !p.Changed() {
		t.Fatal("expected reviewed prepend")
	}
	name, _ := windows.UTF16PtrFromString(path)
	h, e := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if s.Plan(root, dst, false, "").Changed() || p.Apply() == nil {
		t.Error("locked file")
	}
	windows.CloseHandle(h)
	other := filepath.Join(root, "other")
	if e = os.Link(path, other); e != nil {
		t.Fatal(e)
	}
	if s.Plan(root, dst, false, "").Changed() || p.Apply() == nil {
		t.Fatal("hard link")
	}
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(other, path); e != nil {
		t.Fatal(e)
	}
	if s.Plan(root, dst, false, "").Changed() {
		t.Fatal("symlink")
	}
	alias := filepath.Join(root, "alias")
	if e = os.Symlink(src.CodexHome, alias); e != nil {
		t.Fatal(e)
	}
	src.CodexHome = alias
	if ReadInstructions(src).State == "Ready" {
		t.Fatal("redirected home")
	}
}

func TestInstructionRecovery(t *testing.T) {
	for _, after := range []bool{false, true} {
		root := t.TempDir()
		src, dst := instructionHome(t), instructionHome(t)
		guidance(t, filepath.Join(src.CodexHome, "AGENTS.md"), "Shared text")
		s := ReadInstructions(src)
		p := s.Plan(root, dst, false, "")
		j := p.journal
		j.Next = &instructionRevision{Digest: hash([]byte(p.next)), CanUndo: true}
		j.Before = hash([]byte(p.raw))
		j.After = hash([]byte(p.output))
		if e := j.save(p.store); e != nil {
			t.Fatal(e)
		}
		if after {
			if e := p.commit(); e != nil {
				t.Fatal(e)
			}
		}
		q := s.Plan(root, dst, false, "")
		if !after {
			if e := q.Apply(); e != nil {
				t.Fatal(e)
			}
		}
		q = s.Plan(root, dst, false, "")
		if q.State != "No changes" || !q.Undo {
			t.Fatal("lost revision")
		}
		var record instructionJournal
		if json.Unmarshal([]byte(q.record), &record) != nil {
			t.Fatal("journal")
		}
		guidance(t, q.store, strings.Replace(q.record, record.Checksum, "invalid", 1))
		if s.Plan(root, dst, true, "").State != "Conflict" {
			t.Fatal("corrupt journal")
		}
	}
}

func BenchmarkInstructionsNoChanges(b *testing.B) {
	root := b.TempDir()
	src, dst := instructionHome(b), instructionHome(b)
	guidance(b, filepath.Join(src.CodexHome, "AGENTS.md"), strings.Repeat("Keep examples concise.\n", 100))
	if e := ReadInstructions(src).Plan(root, dst, false, "").Apply(); e != nil {
		b.Fatal(e)
	}
	for b.Loop() {
		if ReadInstructions(src).Plan(root, dst, true, "").State != "No changes" {
			b.Fatal("unexpected write")
		}
	}
}

func TestAdoptionOnlyExactBytes(t *testing.T) {
	root := t.TempDir()
	src, dst := instructionHome(t), instructionHome(t)
	const source = "First line\nSecond line\n"
	guidance(t, filepath.Join(src.CodexHome, "AGENTS.md"), source)
	s := ReadInstructions(src)
	path := filepath.Join(dst.CodexHome, "AGENTS.md")
	for _, local := range []string{bom + source, strings.ReplaceAll(source, "\n", "\r\n"), source + "Local", "First line\nOther", "Second line", "First line\n", source + source, source + " "} {
		guidance(t, path, local)
		for _, verb := range []string{"", "adopt", "prepend", "restore"} {
			p := s.Plan(root, dst, false, verb)
			if p.Adopt || p.Prepend || p.Changed() || p.Apply() == nil {
				t.Fatal("partial match allowed", verb)
			}
		}
	}
	guidance(t, path, source)
	if s.Plan(root, dst, true, "adopt").Changed() {
		t.Fatal("automatic adoption")
	}
	p := s.Plan(root, dst, false, "adopt")
	guidance(t, filepath.Join(src.CodexHome, "AGENTS.md"), "Changed")
	if p.Apply() == nil {
		t.Fatal("changed source")
	}
}

func TestAdoptionCrashRecovery(t *testing.T) {
	for _, renamed := range []bool{false, true} {
		root := t.TempDir()
		src, dst := instructionHome(t), instructionHome(t)
		const original = "Shared notes without a final newline"
		path := filepath.Join(dst.CodexHome, "AGENTS.md")
		guidance(t, path, original)
		guidance(t, filepath.Join(src.CodexHome, "AGENTS.md"), original)
		s := ReadInstructions(src)
		p := s.Plan(root, dst, false, "adopt")
		j := p.journal
		j.Next = &instructionRevision{Digest: hash([]byte(p.next)), CanUndo: true, Adopted: true, Backup: p.raw}
		j.Before = hash([]byte(p.raw))
		j.After = hash([]byte(p.output))
		if e := j.save(p.store); e != nil {
			t.Fatal(e)
		}
		if renamed {
			if e := p.commit(); e != nil {
				t.Fatal(e)
			}
		} else {
			if !s.Plan(root, dst, false, "").Adopt || s.Plan(root, dst, true, "").Changed() {
				t.Fatal("unexpected recovery before rename")
			}
			if e := s.Plan(root, dst, false, "adopt").Apply(); e != nil {
				t.Fatal(e)
			}
		}
		const suffix = "\nLocal note."
		guidance(t, path, p.output+suffix)
		q := s.Plan(root, dst, false, "")
		if !q.Undo || q.State != "No changes" || q.journal.Current.Backup != original {
			t.Fatal("lost adoption backup")
		}
		if e := s.Plan(root, dst, false, "rollback").Apply(); e != nil {
			t.Fatal(e)
		}
		if b, e := os.ReadFile(path); e != nil || string(b) != original+suffix {
			t.Fatal("incorrect rollback")
		}
		if s.Plan(root, dst, false, "rollback").Changed() {
			t.Fatal("repeated undo would duplicate local text")
		}
	}
}

func TestAdoptionUndoLineBoundary(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		root := t.TempDir()
		src, dst := instructionHome(t), instructionHome(t)
		path := filepath.Join(dst.CodexHome, "AGENTS.md")
		original := bom + "First" + nl + "Second"
		guidance(t, path, original)
		guidance(t, filepath.Join(src.CodexHome, "AGENTS.md"), original)
		s := ReadInstructions(src)
		p := s.Plan(root, dst, false, "adopt")
		if e := p.Apply(); e != nil {
			t.Fatal(e)
		}
		guidance(t, path, p.output+"Personal"+nl)
		if e := s.Plan(root, dst, false, "rollback").Apply(); e != nil {
			t.Fatal(e)
		}
		if b, e := os.ReadFile(path); e != nil || string(b) != original+nl+"Personal"+nl {
			t.Fatal("merged personal and shared lines")
		}
		if e := os.Remove(path); e != nil {
			t.Fatal(e)
		}
		q := s.Plan(root, dst, false, "")
		if q.Changed() || q.Prepend || !q.Restore {
			t.Fatal("deleted document must require restore")
		}
	}
}
func TestManagedUpdateOverlap(t *testing.T) {
	root := t.TempDir()
	src, dst := instructionHome(t), instructionHome(t)
	source := filepath.Join(src.CodexHome, "AGENTS.md")
	path := filepath.Join(dst.CodexHome, "AGENTS.md")
	guidance(t, source, "Shared notes")
	guidance(t, path, "Personal notes")
	p := ReadInstructions(src).Plan(root, dst, false, "prepend")
	if e := p.Apply(); e != nil {
		t.Fatal(e)
	}
	guidance(t, source, "Shared notes\nPersonal notes")
	s := ReadInstructions(src)
	if s.Plan(root, dst, true, "").Changed() {
		t.Fatal("duplicated personal text during update")
	}
	if e := s.Plan(root, dst, false, "rollback").Apply(); e != nil {
		t.Fatal(e)
	}
	if s.Plan(root, dst, false, "restore").Changed() {
		t.Fatal("duplicated personal text after rollback")
	}
}
