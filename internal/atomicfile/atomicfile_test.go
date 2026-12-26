package atomicfile_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cactus-platform/graft/internal/atomicfile"
)

type cut struct{ r io.Reader }

func (c cut) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err == io.EOF {
		err = errors.New("cut")
	}
	return n, err
}

func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "f")
	if err := atomicfile.Write(path, strings.NewReader("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.Write(path, cut{strings.NewReader("half")}, 0o600); err == nil {
		t.Fatal("an interrupted write must fail")
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Fatalf("the old file must stay: %q", b)
	}
	if err := atomicfile.Write(path, strings.NewReader("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("%q", b)
	}
	if all, _ := os.ReadDir(filepath.Dir(path)); len(all) != 1 {
		t.Fatalf("files are left: %v", all)
	}
}
