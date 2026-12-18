package codex

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// This is not a filesystem path. An unpacked ZIP must never search PATH.
const PortableUnconfigured = "<portable-unconfigured>"

type Problem string

const (
	Missing        Problem = "codex_missing"
	Invalid        Problem = "codex_path_invalid"
	Incompatible   Problem = "codex_incompatible"
	Unconfigured   Problem = "portable_unconfigured"
	Authentication Problem = "authentication_failed"
	Expired        Problem = "session_expired"
	Communication  Problem = "communication_failed"
)

func (p Problem) Error() string {
	switch p {
	case Missing:
		return "Codex CLI missing. Install it or run install.ps1 with -Native and its new path."
	case Invalid:
		return "Invalid Codex CLI path. Use -Native with the full path to codex.exe."
	case Incompatible:
		return "Incompatible Codex CLI. Select a native Windows amd64 codex.exe."
	case Unconfigured:
		return "Run .\\install.ps1 -Portable -Native with the full path to codex.exe."
	case Authentication:
		return "Authentication failed. Check codxs status NAME and sign in to the selected workspace."
	case Expired:
		return "Session expired. Sign in again to the selected workspace."
	case Communication:
		return "Cannot reach the Codex service. Check connectivity and retry."
	}
	return ""
}

// Read only the PE header. Do not start an extra CLI process during launch.
func checkNative(path string) error {
	if !filepath.IsAbs(path) {
		return Invalid
	}
	f, e := os.Open(path)
	if errors.Is(e, os.ErrNotExist) {
		return Missing
	}
	if e != nil {
		return Invalid
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return Invalid
	}
	var b [64]byte
	if _, e = io.ReadFull(f, b[:]); e != nil || string(b[:2]) != "MZ" {
		return Incompatible
	}
	pos := int64(binary.LittleEndian.Uint32(b[60:]))
	if _, e = f.ReadAt(b[:26], pos); e != nil || string(b[:4]) != "PE\x00\x00" ||
		binary.LittleEndian.Uint16(b[4:]) != 0x8664 || binary.LittleEndian.Uint16(b[22:])&0x2002 != 2 ||
		binary.LittleEndian.Uint16(b[24:]) != 0x20b {
		return Incompatible
	}
	return nil
}
