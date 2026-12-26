package archive_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/cactus-platform/graft/internal/archive"
)

func tarball(t *testing.T, heads ...tar.Header) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, h := range heads {
		body := []byte("hello")
		if h.Typeflag != tar.TypeReg {
			body = nil
		}
		h.Size = int64(len(body))
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		w.Write(body)
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func zipped(names ...string) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, n := range names {
		f, _ := w.Create(n)
		f.Write([]byte("hello"))
	}
	w.Close()
	return b.Bytes()
}

func TestUnpack(t *testing.T) {
	for name, data := range map[string][]byte{
		"a.tar.gz": tarball(t, tar.Header{Name: "tool", Typeflag: tar.TypeReg, Mode: 0o755}, tar.Header{Name: "doc", Typeflag: tar.TypeDir, Mode: 0o755}, tar.Header{Name: "doc/x", Typeflag: tar.TypeReg, Mode: 0o644}),
		"a.zip":    zipped("tool", "doc/x"),
	} {
		dir := t.TempDir()
		if err := archive.Unpack(name, data, dir); err != nil {
			t.Fatal(name, err)
		}
		for _, f := range []string{"tool", "doc/x"} {
			if b, err := os.ReadFile(filepath.Join(dir, f)); err != nil || string(b) != "hello" {
				t.Fatal(name, f, string(b), err)
			}
		}
		if info, _ := os.Stat(filepath.Join(dir, "tool")); name == "a.tar.gz" && runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			t.Fatal("the program must be executable")
		}
	}
}

func TestUnpackRefuses(t *testing.T) {
	good := tarball(t, tar.Header{Name: "tool", Typeflag: tar.TypeReg, Mode: 0o755})
	for _, c := range []struct {
		why, name string
		data      []byte
	}{
		{"a path outside", "a.tar.gz", tarball(t, tar.Header{Name: "../evil", Typeflag: tar.TypeReg})},
		{"an absolute path", "a.tar.gz", tarball(t, tar.Header{Name: "/evil", Typeflag: tar.TypeReg})},
		{"a link", "a.tar.gz", tarball(t, tar.Header{Name: "evil", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})},
		{"a hard link", "a.tar.gz", tarball(t, tar.Header{Name: "evil", Typeflag: tar.TypeLink, Linkname: "x"})},
		{"a path outside, in a zip", "a.zip", zipped("../evil")},
		{"the end is missing", "a.tar.gz", good[:len(good)/2]},
		{"another kind of file", "a.rar", good},
	} {
		dir := filepath.Join(t.TempDir(), "in")
		os.Mkdir(dir, 0o755)
		if err := archive.Unpack(c.name, c.data, dir); err == nil {
			t.Errorf("accepted: %s", c.why)
		}
		if _, err := os.Lstat(filepath.Join(dir, "..", "evil")); err == nil {
			t.Errorf("written outside: %s", c.why)
		}
	}
}
