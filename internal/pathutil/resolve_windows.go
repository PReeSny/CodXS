// Package pathutil resolves absolute filesystem paths for profiles and projects.
package pathutil

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Resolve follows the same reparse points as opening the directory. Go's
// EvalSymlinks treats NTFS junctions as irregular files, even mid-path.
func Resolve(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, share, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if n >= uint32(len(buf)) {
			buf = make([]uint16, n+1)
			continue
		}
		name := windows.UTF16ToString(buf[:n])
		if tail, ok := strings.CutPrefix(name, "\\\\?\\UNC\\"); ok {
			return "\\\\" + tail, nil
		}
		if local, ok := strings.CutPrefix(name, "\\\\?\\"); ok && len(filepath.VolumeName(local)) == 2 && filepath.IsAbs(local) {
			return local, nil
		}
		return "", &os.PathError{Op: "resolve", Path: path, Err: os.ErrInvalid}
	}
}

// Optional allows a not-yet-created suffix, but never skips an existing
// reparse point whose target is missing, inaccessible or cyclic.
func Optional(path string) (string, error) {
	parent := path
	for {
		resolved, err := Resolve(parent)
		if err == nil {
			if parent == path {
				return resolved, nil
			}
			info, e := os.Stat(resolved)
			if e != nil {
				return "", e
			}
			if !info.IsDir() {
				return "", &os.PathError{Op: "resolve", Path: parent, Err: os.ErrInvalid}
			}
			tail, e := filepath.Rel(parent, path)
			if e != nil {
				return "", e
			}
			return filepath.Join(resolved, tail), nil
		}
		if !os.IsNotExist(err) || filepath.Dir(parent) == parent {
			return "", err
		}
		if _, e := os.Lstat(parent); !os.IsNotExist(e) {
			return "", err
		}
		parent = filepath.Dir(parent)
	}
}
