package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/PReeSny/codxs/internal/codex"
	"github.com/PReeSny/codxs/internal/config"
)

// Only the installed Windows entry point uses a fixed registry and a native
// runner. Never allow the current project or a parent CodXS to redirect either.
func installed(args []string) []string {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "CodXS executable unavailable")
		os.Exit(1)
	}
	if runtime.GOOS != "windows" || !strings.EqualFold(filepath.Base(exe), "codxs.exe") {
		return args
	}
	// Scoop persists share as a junction. Resolve it before a new profile
	// records an absolute path under a removable version directory.
	share := filepath.Join(filepath.Dir(exe), "..", "share")
	// Windows junctions may have ModeIrregular rather than ModeSymlink.
	if target, linkErr := os.Readlink(share); linkErr == nil && filepath.IsAbs(target) {
		share = target

	}
	root := config.DataRoot(share)
	dir := filepath.Dir(exe)
	winget := false
	// A portable WinGet package has no persistent sibling share directory.
	// Both the alias and the extracted executable use the same per-user pin.
	if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
		base := filepath.Join(local, "Microsoft", "WinGet")
		if strings.EqualFold(dir, filepath.Join(base, "Links")) ||
			(strings.EqualFold(filepath.Dir(dir), filepath.Join(base, "Packages")) &&
				strings.HasPrefix(strings.ToLower(filepath.Base(dir)), "preesny.codxs_")) {
			winget = true
			root = config.DataRoot(local, "WinGet")
		}
	}
	portable := false
	if !winget {
		_, markerErr := os.Lstat(filepath.Join(dir, "codxs.portable"))
		if markerErr == nil || !os.IsNotExist(markerErr) {
			local := os.Getenv("LOCALAPPDATA")
			if !filepath.IsAbs(local) || !validPortable(exe) {
				fmt.Fprintln(os.Stderr, "Invalid portable package. Verify SHA256SUMS and extract the entire ZIP again.")
				os.Exit(1)
			}
			portable = true
			root = config.DataRoot(local, "Portable")
		} else if !strings.EqualFold(filepath.Base(dir), "bin") {
			fmt.Fprintln(os.Stderr, "Incomplete CodXS package. Extract the entire ZIP or reinstall CodXS.")
			os.Exit(1)
		}
	}
	path, err := os.ReadFile(filepath.Join(root, "native.txt"))
	native := strings.TrimSpace(string(path))
	if portable && os.IsNotExist(err) {
		native = codex.PortableUnconfigured
	} else if err != nil || !filepath.IsAbs(native) || !strings.EqualFold(filepath.Base(native), "codex.exe") {
		option := ""
		if winget {
			option = "-WinGet "
		} else if portable {
			option = "-Portable "
		}
		fmt.Fprintf(os.Stderr, "Missing or invalid Codex CLI path. Run install.ps1 %s-Native with the full path to codex.exe.\n", option)
		os.Exit(1)
	}
	for k, v := range map[string]string{"CODXS_HOME": filepath.Join(root, "registry"), "CODXS_PROFILES_HOME": filepath.Join(root, "profiles"), "CODXS_CATALOG_HOME": filepath.Join(root, "catalog"), "CODXS_CODEX_BIN": native} {
		if os.Setenv(k, v) != nil {
			os.Exit(1)
		}
	}
	if len(args) == 0 {
		return []string{"ui"}
	}
	return args
}

// Only the unpacked ZIP has a marker next to the binary. Never infer
// portable mode from a missing installed pin or from the working directory.
func validPortable(exe string) bool {
	dir := filepath.Dir(exe)
	marker, e := os.ReadFile(filepath.Join(dir, "codxs.portable"))
	if e != nil || string(marker) != "codxs-portable-v1\n" {
		return false
	}
	sums, e := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if e != nil {
		return false
	}
	f, e := os.Open(exe)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return false
	}
	for name, digest := range map[string]string{strings.ToLower(filepath.Base(exe)): fmt.Sprintf("%x", h.Sum(nil)), "codxs.portable": fmt.Sprintf("%x", sha256.Sum256(marker))} {
		count := 0
		for _, line := range strings.Split(string(sums), "\n") {
			if strings.HasSuffix(line, "  "+name) {
				if line != digest+"  "+name {
					return false
				}
				count++
			}
		}
		if count != 1 {
			return false
		}
	}
	return true
}
