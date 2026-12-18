//go:build !windows

package config

import (
	"fmt"
	"os"
	"syscall"
)

func DirectoryID(path string) (string, error) {
	s, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !s.IsDir() {
		return "", fmt.Errorf("not a directory")
	}
	st := s.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("unix:%x:%x", st.Dev, st.Ino), nil
}
