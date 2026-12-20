//go:build !windows

package pathutil

import "path/filepath"

func Resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }

func Optional(path string) (string, error) {
	resolved, err := Resolve(path)
	if err != nil {
		return path, nil
	}
	return resolved, nil
}
