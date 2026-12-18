package config

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func DirectoryID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var s windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &s); err != nil {
		return "", err
	}
	if s.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return "", fmt.Errorf("not a directory")
	}
	return fmt.Sprintf("win:%x:%x:%x", s.VolumeSerialNumber, s.FileIndexHigh, s.FileIndexLow), nil
}
