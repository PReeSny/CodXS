package codex

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/PReeSny/codxs/scripts"
)

// Pin belongs to this installed entry point only. Never inherit it from a project.
var Pin string

func pinned() (string, error) {
	raw, e := os.ReadFile(Pin)
	if e != nil {
		return "", Missing
	}
	name := strings.TrimSpace(string(raw))
	if !filepath.IsAbs(name) || !strings.EqualFold(filepath.Base(name), "codex.exe") {
		return "", Invalid
	}
	resolved, e := filepath.EvalSymlinks(name)
	if e != nil {
		return "", Missing
	}
	if !strings.EqualFold(resolved, name) {
		return "", Invalid
	}
	if e = checkNative(name); e != nil {
		return "", e
	}
	digest, e := os.ReadFile(Pin + ".sha256")
	if e != nil {
		return "", Invalid
	}
	f, e := os.Open(name)
	if e != nil {
		return "", Missing
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil || !strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), strings.TrimSpace(string(digest))) {
		return "", Invalid
	}
	return name, nil
}

// Repair runs once on a cache miss or on explicit request. Paths are data,
// never PowerShell source. Only the selected version probe sees the empty home.
func Repair(manual string) error {
	if Pin == "" {
		return Missing
	}
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return Invalid
	}
	ps := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0")
	source := "$ErrorActionPreference='Stop'\n" + scripts.Resolver() + "\nSet-CodXSNative $env:CX_PIN (Find-CodXSNative $env:CX_MANUAL $env:CX_PIN)"
	buf := make([]byte, 0, len(source)*2)
	for _, c := range utf16.Encode([]rune(source)) {
		buf = binary.LittleEndian.AppendUint16(buf, c)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(ps, "powershell.exe"), "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf))
	cmd.Dir = ps
	for _, k := range []string{"SystemRoot", "WINDIR", "COMSPEC", "PATHEXT", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "PATH", "ProgramFiles", "ProgramData", "SystemDrive"} {
		cmd.Env = append(cmd.Env, k+"="+os.Getenv(k))
	}
	cmd.Env = append(cmd.Env, "PSModulePath="+filepath.Join(ps, "Modules"), "CX_PIN="+Pin, "CX_MANUAL="+manual)
	if err := cmd.Run(); err != nil {
		return Missing
	}
	name, e := pinned()
	if e != nil {
		return e
	}
	return os.Setenv("CODXS_CODEX_BIN", name)
}

func Configure(pin string, portable bool) {
	Pin = pin
	name, e := pinned()
	if e != nil {
		if Repair("") == nil {
			return
		}
		name = PortableUnconfigured
		if !portable {
			name = NativeUnavailable
		}
	}
	if os.Setenv("CODXS_CODEX_BIN", name) != nil {
		os.Exit(1)
	}
}

const NativeUnavailable = "<native-unavailable>"
