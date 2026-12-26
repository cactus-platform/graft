// Package selfreplace replaces a program that may be running.
package selfreplace

import (
	"os"
	"runtime"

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
	next, old := path+".new", path+".old"
	defer os.Remove(next)
	if err := atomicfile.Write(next, f, 0o755); err != nil {
		return err
	}
	os.Remove(old) // from the last time
	if err := os.Rename(path, old); err != nil {
		return err
	}
	if err := os.Rename(next, path); err != nil {
		os.Rename(old, path)
		return err
	}
	return nil
}
