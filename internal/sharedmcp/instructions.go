package sharedmcp

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/PReeSny/codxs/internal/config"
)

const (
	startInstructions = "<!-- codxs:instructions:start -->"
	endInstructions   = "<!-- codxs:instructions:end -->"
	bom               = "\uFEFF"
	maxDocument       = 16 << 20
)

type document struct{ prefix, block, local string }

func splitDocument(s string) (document, error) {
	var d document
	if !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool { return r < 32 && r != 10 && r != 13 && r != 9 }) >= 0 {
		return d, ErrFormat
	}
	if strings.HasPrefix(s, bom) {
		d.prefix = bom
		s = s[len(bom):]
	}
	d.local = s
	markers := strings.Count(strings.ToLower(s), "codxs:instructions")
	if markers == 0 {
		return d, nil
	}
	if markers != 2 || !strings.HasPrefix(s, startInstructions) {
		return d, ErrConflict
	}
	rest := s[len(startInstructions):]
	nl := "\n"
	if strings.HasPrefix(rest, "\r\n") {
		nl = "\r\n"
	}
	body, local, ok := strings.Cut(rest, nl+endInstructions+nl)
	if !ok || !strings.HasPrefix(body, nl) {
		return d, ErrConflict
	}
	d.block = s[:len(s)-len(local)]
	d.local = local
	return d, nil
}

func readInstruction(path string, limit int) (string, bool, error) {
	f, e := openInstructionFile(path)
	if os.IsNotExist(e) {
		return "", false, nil
	}
	if e != nil {
		return "", false, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if e != nil || len(b) > limit {
		return "", false, ErrStorage
	}
	return string(b), true, nil
}

func checkHome(p config.Profile) error {
	id, e := config.DirectoryID(p.CodexHome)
	if e != nil || p.ID == "" || id != p.Identity {
		return ErrConflict
	}
	for dir := p.CodexHome; ; dir = filepath.Dir(dir) {
		if _, e := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(e) {
			return ErrUnsafe
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return nil
}

type InstructionSource struct {
	State    string `json:"state"`
	Override bool   `json:"override,omitempty"`
	profile  config.Profile
	text     string
}

func DisabledInstructions(p config.Profile) InstructionSource {
	return InstructionSource{State: "Off", profile: p}
}

func ReadInstructions(p config.Profile) InstructionSource {
	s := InstructionSource{State: "Unavailable", profile: p}
	release, e := pinDirectory(p.CodexHome)
	if e != nil {
		return s
	}
	defer release()
	if checkHome(p) != nil {
		return s
	}
	s.Override = hasOverride(p.CodexHome)
	raw, ok, e := readInstruction(filepath.Join(p.CodexHome, "AGENTS.md"), maxDocument)
	if e != nil || !ok {
		return s
	}
	d, e := splitDocument(raw)
	if e != nil || d.block != "" || sensitive(d.local) || strings.ContainsAny(d.local, "\u202a\u202b\u202d\u202e\u2066\u2067\u2068\u2069") {
		s.State = "Conflict"
		return s
	}
	if strings.TrimSpace(d.local) == "" {
		return s
	}
	s.text = raw
	s.State = "Ready"
	return s
}

func hasOverride(home string) bool {
	raw, _, e := readInstruction(filepath.Join(home, "AGENTS.override.md"), maxDocument)
	return e != nil || strings.TrimSpace(strings.TrimPrefix(raw, bom)) != ""
}

// The journal is private to the registry. A prepared record covers both
// sides of the atomic rename, even if the process stops before finalization.
type instructionRevision struct {
	Digest  string
	Paused  bool
	Backup  string
	CanUndo bool
	Adopted bool `json:",omitempty"`
}
type instructionJournal struct {
	Identity      string
	Current       instructionRevision
	Next          *instructionRevision `json:",omitempty"`
	Before, After string
	Checksum      string
}

func (j instructionJournal) checksum() string { j.Checksum = ""; return digestValue(j) }
func (j instructionJournal) save(path string) error {
	j.Checksum = j.checksum()
	data, e := json.Marshal(j)
	if e != nil {
		return e
	}
	if err := atomicWrite(path, data, 0600); err != nil {
		return err
	}
	stored, ok, err := readInstruction(path, 16*maxDocument)
	if err != nil || !ok || stored != string(data) {
		return ErrStorage
	}
	return nil
}

type InstructionPlan struct {
	Adopt    bool   `json:"adopt,omitempty"`
	Prepend  bool   `json:"prepend,omitempty"`
	Keep     bool   `json:"keep,omitempty"`
	State    string `json:"state"`
	Override bool   `json:"override,omitempty"`
	Restore  bool   `json:"restore,omitempty"`
	Remove   bool   `json:"remove,omitempty"`
	Undo     bool   `json:"rollback,omitempty"`

	source                                           InstructionSource
	profile                                          config.Profile
	journal                                          instructionJournal
	path, store, raw, previous, next, output, record string
	exists                                           bool
}

func (p InstructionPlan) SameInput(other InstructionPlan) bool {
	return p.profile.ID == other.profile.ID && p.profile.Identity == other.profile.Identity && p.record == other.record && p.exists == other.exists && p.raw == other.raw && p.Override == other.Override && p.source.text == other.source.text
}

func (p InstructionPlan) Proof() string {
	return digestValue([]any{p, p.profile.ID, p.profile.Identity, p.source.profile.Identity, hash([]byte(p.source.text)), p.exists, hash([]byte(p.raw)), hash([]byte(p.record)), hash([]byte(p.output))})
}

// Only the interactive reviewer requests text. No instruction bytes are exported.
func (p InstructionPlan) Differences() (string, string) { return p.previous, p.next }

func normalized(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// Exact containment or an identical nonblank line is enough to withhold
// prepending. Never infer which part of a personal document can be removed.
func instructionsOverlap(local, source string) bool {
	a, b := normalized(local), normalized(source)
	if a == "" || b == "" {
		return false
	}
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return true
	}
	lines := make(map[string]bool)
	for line := range strings.SplitSeq(a, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines[line] = true
		}
	}
	for line := range strings.SplitSeq(b, "\n") {
		if lines[strings.TrimSpace(line)] {
			return true
		}
	}
	return false
}

func (s InstructionSource) Plan(root string, pr config.Profile, auto bool, action string) InstructionPlan {
	p := InstructionPlan{State: "Unavailable", profile: pr, source: s, path: filepath.Join(pr.CodexHome, "AGENTS.md"), store: filepath.Join(root, "instructions-"+hash([]byte(pr.ID))+".json")}
	release, e := pinDirectory(pr.CodexHome)
	if e != nil {
		return p
	}
	defer release()
	closeRoot, e := pinDirectory(root)
	if e != nil {
		return p
	}
	defer closeRoot()
	if checkHome(pr) != nil || pr.Identity == s.profile.Identity {
		return p
	}
	p.Override = hasOverride(pr.CodexHome)
	p.raw, p.exists, e = readInstruction(p.path, maxDocument)
	if e != nil {
		return p
	}
	p.State = "Conflict"
	d, e := splitDocument(p.raw)
	if e != nil {
		return p
	}
	p.previous = d.block
	var found bool
	p.record, found, e = readInstruction(p.store, 16*maxDocument)
	if e != nil {
		return p
	}
	j := &p.journal
	if found {
		if json.Unmarshal([]byte(p.record), j) != nil || j.Identity != pr.Identity || j.checksum() != j.Checksum {
			return p
		}
		if j.Next != nil {
			switch hash([]byte(p.raw)) {
			case j.After:
				j.Current = *j.Next
			case j.Before:
			default:
				// Personal edits after a crash do not change the managed revision.
				prior, e := splitDocument(j.Next.Backup)
				if e != nil {
					return p
				}
				switch {
				case hash([]byte(d.block)) == j.Next.Digest || j.Next.Digest == "" && d.block == "":
					j.Current = *j.Next
				case d.block == prior.block:
				default:
					return p
				}
			}
			j.Next = nil
		}
	} else {
		j.Identity = pr.Identity
	}
	r := j.Current
	intact := r.Digest == hash([]byte(d.block)) || r.Digest == "" && d.block == ""
	p.Remove = d.block != "" && r.Digest != ""
	p.Undo = r.CanUndo && intact
	prefix := d.prefix
	switch action {
	case "keep":
		if r.Paused || intact || r.Digest == "" {
			return p
		}
		p.next = d.block
		p.State = "Keep"
	case "remove":
		if !p.Remove {
			return p
		}
		p.State = "Remove"
	case "rollback":
		if !p.Undo {
			return p
		}
		prev, e := splitDocument(r.Backup)
		if e != nil {
			return p
		}
		p.next = prev.block
		if r.Adopted {
			// Undo the wrapper, not the text that belonged to the recipient.
			// Any later personal edits remain after the original document.
			separator := ""
			if d.local != "" && !strings.HasSuffix(prev.local, "\n") && !strings.HasPrefix(d.local, "\n") && !strings.HasPrefix(d.local, "\r\n") {
				separator = "\n"
				if strings.HasPrefix(d.block, startInstructions+"\r\n") {
					separator = "\r\n"
				}
			}
			d.local = prev.local + separator + d.local
		}
		p.State = "Rollback"
	default:
		if s.State != "Ready" {
			p.State = s.State
			return p
		}
		text := strings.TrimPrefix(s.text, bom)
		nl := "\n"
		if strings.HasPrefix(d.block, startInstructions+"\r\n") || d.block == "" && (strings.Contains(d.local, "\r\n") || d.local == "" && strings.Contains(text, "\r\n")) {
			nl = "\r\n"
		}
		if !p.exists && strings.HasPrefix(s.text, bom) {
			prefix = bom
		}
		p.next = startInstructions + nl + text + nl + endInstructions + nl
		// An unmanaged, nonempty file is never an automatic Add. This
		// invariant survives preview cancellation, source changes and restarts
		// without making a read-only preview mutate the registry.
		if d.block == "" && r.Digest == "" && d.local != "" {
			p.Adopt = p.raw == s.text
			if p.Adopt {
				p.previous = d.local
			}
			p.Prepend = !p.Adopt && !instructionsOverlap(d.local, text)
			if auto {
				return p
			}
			switch {
			case action == "adopt" && p.Adopt:
				p.State = "Adopt"
				d.local = ""
			case action == "prepend" && p.Prepend:
				p.State = "Prepend"
			default:
				return p
			}
			break
		}
		if d.block != p.next && instructionsOverlap(d.local, text) {
			return p
		}
		p.Restore = r.Digest != "" && (!intact || r.Paused) || r.Paused && d.block == ""
		p.Keep = p.Restore && !r.Paused
		if !intact || r.Paused {
			if action != "restore" || !p.Restore {
				return p
			}
		} else if action != "" {
			return p
		}
		p.State = "Update"
		if d.block == "" {
			p.State = "Add"
		}
		if d.block == p.next && !r.Paused && intact {
			p.State = "No changes"
		}
		if auto && pr.External && p.State != "No changes" {
			p.State = "Pending"
		}
	}
	p.output = prefix + p.next + d.local
	if len(p.output) > maxDocument {
		p.State = "Unavailable"
	}
	return p
}

func (p InstructionPlan) Changed() bool {
	switch p.State {
	case "Add", "Update", "Remove", "Rollback", "Keep", "Adopt", "Prepend":
		return true
	}
	return false
}

func (p InstructionPlan) Apply() error {
	if !p.Changed() {
		return ErrConflict
	}
	release, e := pinDirectory(p.profile.CodexHome)
	if e != nil {
		return e
	}
	defer release()
	closeRoot, e := pinDirectory(filepath.Dir(p.store))
	if e != nil {
		return e
	}
	defer closeRoot()
	if checkHome(p.profile) != nil || hasOverride(p.profile.CodexHome) != p.Override {
		return ErrConflict
	}
	if p.State == "Add" || p.State == "Update" || p.State == "Adopt" || p.State == "Prepend" {
		fresh := ReadInstructions(p.source.profile)
		if fresh.State != "Ready" || fresh.text != p.source.text || fresh.Override != p.source.Override {
			return ErrConflict
		}
	}
	record, _, e := readInstruction(p.store, 16*maxDocument)
	if e != nil || record != p.record {
		return ErrConflict
	}
	j := p.journal
	j.Next = &instructionRevision{Digest: hash([]byte(p.next)), Paused: p.State == "Remove" || p.State == "Rollback", Backup: p.raw, CanUndo: true}
	j.Next.Adopted = p.State == "Adopt"
	if p.State == "Rollback" && j.Current.Adopted {
		// The restored document is unmanaged. Re-adoption requires a new
		// review and must never append a second copy on a subsequent undo.
		j.Next = &instructionRevision{Paused: true, Backup: p.raw}
	}
	j.Before = hash([]byte(p.raw))
	j.After = hash([]byte(p.output))
	raw, exists, e := readInstruction(p.path, maxDocument)
	if e != nil || raw != p.raw || exists != p.exists {
		return ErrConflict
	}
	if p.State == "Keep" {
		j.Next = nil
		j.Current.Paused = true
		return j.save(p.store)
	}
	if p.raw != p.output {
		if e = j.save(p.store); e != nil {
			return e
		}
		if e = p.commit(); e != nil {
			// No rename occurred. Do not leave a stale intent masking later local edits.
			_ = p.journal.save(p.store)
			return e
		}
	}
	raw, ok, e := readInstruction(p.path, maxDocument)
	if e != nil || !ok || raw != p.output {
		return ErrConflict
	}
	j.Current = *j.Next
	j.Next = nil
	return j.save(p.store)
}

func (p InstructionPlan) commit() error {
	f, e := newInstructionFile(p.profile.CodexHome)
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	_, e = f.WriteString(p.output)
	if e == nil {
		e = f.Sync()
	}
	if e != nil {
		return e
	}
	if p.exists {
		guard, e := openInstructionFile(p.path)
		if e != nil {
			return e
		}
		defer guard.Close()
	}
	if checkHome(p.profile) != nil {
		return ErrConflict
	}
	raw, exists, e := readInstruction(p.path, maxDocument)
	if e != nil || raw != p.raw || exists != p.exists {
		return ErrConflict
	}
	return replaceInstruction(f, p.path, p.exists)
}
