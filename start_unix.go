//go:build unix

package graft

import (
	"os"
	"syscall"

	"github.com/cactus-platform/graft/cambium"
)

// replace only returns if it fails.
func replace(program string, inv *cambium.Invocation) error {
	err := syscall.Exec(program, append([]string{program}, inv.Args...), inv.Env)
	return &os.PathError{Op: "run", Path: program, Err: err}
}
