// Command mytool shows how to give a program its own version manager. The
// versions come from a folder here, to show a Source; most programs use
// source.GitHub.
package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/cactus-platform/graft"
	"github.com/cactus-platform/graft/cambium"
)

// folder is a Source with one folder for each version.
type folder string

func (f folder) Versions(context.Context) ([]string, error) {
	entries, err := os.ReadDir(string(f))
	if err != nil {
		return nil, err
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all, nil
}

func (f folder) Fetch(_ context.Context, version, dir string) error {
	return os.CopyFS(dir, os.DirFS(filepath.Join(string(f), version)))
}

func main() {
	cambium.Main(graft.New(graft.Config{
		Name:   "mytool",
		Source: folder(os.Getenv("MYTOOL_RELEASES")),
	}))
}
