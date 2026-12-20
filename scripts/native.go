// Package scripts shares the exact installer resolver with the Windows launcher.
package scripts

import (
	_ "embed"
	"strings"
)

//go:embed install.ps1
var installer string

func Resolver() string {
	_, rest, _ := strings.Cut(installer, "# BEGIN NATIVE RESOLVER")
	source, _, _ := strings.Cut(rest, "# END NATIVE RESOLVER")
	return source
}
