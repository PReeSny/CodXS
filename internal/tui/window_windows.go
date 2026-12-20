package tui

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Environment markers can survive a switch of terminal. Check the nearest
// terminal ancestor before sending a request to its command-line client.
func windowAncestor() string {
	pid, birth := uint32(os.Getppid()), processBirth(uint32(os.Getpid()))
	for depth := 0; pid != 0 && depth < 16; depth++ {
		started := processBirth(pid)
		if started == 0 || started > birth {
			return ""
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return ""
		}
		var info windows.PROCESS_BASIC_INFORMATION
		var path [windows.MAX_PATH * 4]uint16
		n := uint32(len(path))
		query := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil)
		err = windows.QueryFullProcessImageName(h, 0, &path[0], &n)
		windows.CloseHandle(h)
		if err != nil || query != nil {
			return ""
		}
		image := windows.UTF16ToString(path[:n])
		switch strings.ToLower(filepath.Base(image)) {
		case "windowsterminal.exe", "wezterm-gui.exe", "wezterm-mux-server.exe":
			return image
		case "conhost.exe":
			return ""
		}
		pid, birth = uint32(info.InheritedFromUniqueProcessId), started
	}
	return ""
}

// Let Windows choose its default console host. Leave STARTF_USESTDHANDLES
// unset so the child gets its own interactive input and output.
func systemWindow(exe, cwd, id string) error {
	app, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return errTerminal
	}
	dir, err := windows.UTF16PtrFromString(cwd)
	if err != nil {
		return errTerminal
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{exe, "open", "--id", id}))
	if err != nil {
		return errTerminal
	}
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if windows.CreateProcess(app, line, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, dir, &si, &pi) != nil {
		return errTerminal
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return nil
}
