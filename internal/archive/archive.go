// Package archive unpacks the archives of releases.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const most = 1 << 30 // bytes in all, against archives that never end

// Unpack writes the files of a .tar.gz or .zip into dir. Links, and paths that
// leave dir, are refused.
func Unpack(name string, data []byte, dir string) error {
	left := int64(most)
	put := func(path string, mode os.FileMode, r io.Reader) error {
		if !filepath.IsLocal(filepath.FromSlash(path)) {
			return fmt.Errorf("%s: unsafe path %q", name, path)
		}
		to := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644|mode&0o111)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(r, left+1))
		if left -= n; left < 0 {
			err = fmt.Errorf("%s is too large", name)
		}
		return errors.Join(err, f.Close())
	}
	switch {
	case strings.HasSuffix(name, ".tar.gz"):
		z, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		t := tar.NewReader(z)
		for {
			h, err := t.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			switch h.Typeflag {
			case tar.TypeDir: // made with the files in it
			case tar.TypeReg:
				if err := put(h.Name, os.FileMode(h.Mode), t); err != nil {
					return err
				}
			default:
				return fmt.Errorf("%s: %q is not a plain file", name, h.Name)
			}
		}
	case strings.HasSuffix(name, ".zip"):
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for _, e := range z.File {
			if e.FileInfo().IsDir() {
				continue
			}
			if !e.Mode().IsRegular() {
				return fmt.Errorf("%s: %q is not a plain file", name, e.Name)
			}
			r, err := e.Open()
			if err != nil {
				return err
			}
			if err := errors.Join(put(e.Name, e.Mode(), r), r.Close()); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("%s is neither a .tar.gz nor a .zip", name)
}
