package sharedmcp

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Pin the directory chain against rename while checking and replacing a file.
// OPEN_REPARSE_POINT also rejects junctions and non-symlink reparse tags.
func pinDirectory(path string) (func(), error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || filepath.Clean(path) != path {
		return nil, ErrUnsafe
	}
	var handles []windows.Handle
	release := func() {
		for _, h := range handles {
			windows.CloseHandle(h)
		}
	}
	var chain []string
	for dir := path; ; dir = filepath.Dir(dir) {
		chain = append(chain, dir)
		if filepath.Dir(dir) == dir {
			break
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		h, err := openInstructionPath(chain[i], true)
		if err != nil {
			release()
			return nil, err
		}
		handles = append(handles, h)
	}
	return release, nil
}

func openInstructionPath(path string, dir bool) (windows.Handle, error) {
	p, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return 0, ErrUnsafe
	}
	access, share := uint32(windows.GENERIC_READ), uint32(windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE)
	if dir {
		access = windows.FILE_READ_ATTRIBUTES
		share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE
	}
	h, e := windows.CreateFile(p, access, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if e != nil {
		return 0, e
	}
	var s windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &s) != nil || s.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (s.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != dir || !dir && s.NumberOfLinks != 1 {
		windows.CloseHandle(h)
		return 0, ErrUnsafe
	}
	return h, nil
}

func openInstructionFile(path string) (*os.File, error) {
	h, e := openInstructionPath(path, false)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(h), path), nil
}

// Stage through one exclusive handle from creation to rename. A path
// replacement between writing and reopening must never change the payload.
func newInstructionFile(home string) (*os.File, error) {
	var nonce [16]byte
	rand.Read(nonce[:])
	path := filepath.Join(home, fmt.Sprintf(".instructions-%x", nonce))
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(name, windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(h), path), nil
}

// FileRenameInfoEx allows an atomic replacement while our read handle
// denies competing writers. New files must never replace an unexpected file.
func replaceInstruction(f *os.File, path string, exists bool) error {
	h := windows.Handle(f.Fd())
	to, e := windows.UTF16FromString(path)
	if e != nil {
		return e
	}
	type renameInfo struct {
		Flags uint32
		Root  windows.Handle
		Size  uint32
		Name  [1]uint16
	}
	buf := make([]byte, int(unsafe.Offsetof(renameInfo{}.Name))+len(to)*2)
	info := (*renameInfo)(unsafe.Pointer(&buf[0]))
	if exists {
		info.Flags = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
	}
	info.Size = uint32(len(to)-1) * 2
	copy(unsafe.Slice(&info.Name[0], len(to)), to)
	return windows.SetFileInformationByHandle(h, windows.FileRenameInfoEx, &buf[0], uint32(len(buf)))
}
