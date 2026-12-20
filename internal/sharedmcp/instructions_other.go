//go:build !windows

package sharedmcp

import "os"

// Instruction projection requires native Windows path and sharing semantics.
func pinDirectory(string) (func(), error)             { return nil, ErrPlatform }
func openInstructionFile(string) (*os.File, error)    { return nil, ErrPlatform }
func newInstructionFile(string) (*os.File, error)     { return nil, ErrPlatform }
func replaceInstruction(*os.File, string, bool) error { return ErrPlatform }
