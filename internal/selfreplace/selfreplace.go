// Package selfreplace replaces a program that may be running.
package selfreplace

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/cactus-platform/graft/internal/atomicfile"
)

// Replace puts the file at with in the place of the program at path. If it
// fails, the old program is still there.
func Replace(path, with string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	f, err := os.Open(with)
	if err != nil {
		return err
	}
	defer f.Close()
	if runtime.GOOS != "windows" {
		return atomicfile.Write(path, f, info.Mode().Perm())
	}
	// Windows does not overwrite a running program, but lets it be renamed.
	next := path + ".new"
	defer os.Remove(next)
	if err := atomicfile.Write(next, f, 0o755); err != nil {
		return err
	}
	// Those from before may still run too, and then stay until the next time.
	olds, _ := filepath.Glob(path + ".old-*")
	for _, o := range olds {
		os.Remove(o)
	}
	old := fmt.Sprintf("%s.old-%d", path, time.Now().UnixNano())
	if err := os.Rename(path, old); err != nil {
		return err
	}
	if err := os.Rename(next, path); err != nil {
		os.Rename(old, path)
		return err
	}
	return nil
}
