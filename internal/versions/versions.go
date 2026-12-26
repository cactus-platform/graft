// Package versions keeps versions of a program side by side, one folder each.
package versions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var valid = regexp.MustCompile(`\A(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\z`)

// Valid reports whether v is a full version, such as 1.2.0. It is then also safe
// in paths and URLs.
func Valid(v string) bool { return valid.MatchString(v) }

// Compare orders two valid versions.
func Compare(a, b string) int {
	return slices.CompareFunc(strings.Split(a, "."), strings.Split(b, "."), func(x, y string) int {
		m, _ := strconv.ParseUint(x, 10, 64)
		n, _ := strconv.ParseUint(y, 10, 64)
		return cmp.Compare(m, n)
	})
}

// Match finds the newest version that is want or begins with it: 1.2 matches
// 1.2.9 but not 1.20.0. An empty want matches all. Without a match it is empty.
func Match(want string, all []string) string {
	best := ""
	for _, v := range all {
		if (want == "" || v == want || strings.HasPrefix(v, want+".")) && (best == "" || Compare(v, best) > 0) {
			best = v
		}
	}
	return best
}

// NotInstalled is the error for a version that is missing.
type NotInstalled struct{ Tool, Version string }

func (e *NotInstalled) Error() string { return e.Tool + " " + e.Version + " is not installed" }

// Store is a folder of versions, which each contain the file Program.
type Store struct{ Dir, Program string }

// Path is the folder of a version.
func (s Store) Path(v string) string { return filepath.Join(s.Dir, v) }

// Has reports whether a version is installed, with its program.
func (s Store) Has(v string) bool { return Valid(v) && isFile(filepath.Join(s.Path(v), s.Program)) }

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// List returns the installed versions, the newest first.
func (s Store) List() ([]string, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var all []string
	for _, e := range entries {
		if s.Has(e.Name()) {
			all = append(all, e.Name())
		}
	}
	slices.SortFunc(all, func(a, b string) int { return Compare(b, a) })
	return all, nil
}

// Install lets fetch fill a temporary folder, which becomes the version only if
// that succeeds.
func (s Store) Install(ctx context.Context, v string, fetch func(ctx context.Context, v, dir string) error) error {
	if !Valid(v) {
		return fmt.Errorf("%q is not a version such as 1.2.0", v)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.Dir, ".new-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // nothing is there once renamed
	if err := fetch(ctx, v, tmp); err != nil {
		return err
	}
	if !isFile(filepath.Join(tmp, s.Program)) {
		return fmt.Errorf("version %s does not contain %s", v, s.Program)
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if !s.Has(v) { // a folder without the program is of no use
		if err := os.RemoveAll(s.Path(v)); err != nil {
			return err
		}
	}
	err = os.Rename(tmp, s.Path(v))
	if err != nil && s.Has(v) { // installed by another process meanwhile
		return nil
	}
	return err
}

// Remove deletes a version. It is renamed first, so that it is never half there.
func (s Store) Remove(v string) error {
	if !Valid(v) {
		return fmt.Errorf("%q is not a version such as 1.2.0", v)
	}
	old := filepath.Join(s.Dir, ".old-"+v)
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(s.Path(v), old); err != nil {
		return err
	}
	return os.RemoveAll(old)
}
