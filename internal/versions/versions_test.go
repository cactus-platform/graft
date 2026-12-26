package versions_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cactus-platform/graft/internal/versions"
)

func TestValid(t *testing.T) {
	for v, want := range map[string]bool{
		"1.2.3": true, "0.0.0": true, "10.20.30": true,
		"1.2": false, "v1.2.3": false, "1.2.3-rc.1": false, "01.2.3": false, "1.2.3/..": false, "": false, "../x": false, "1.2.3\n": false,
	} {
		if versions.Valid(v) != want {
			t.Errorf("%q", v)
		}
	}
}

func TestMatchTakesTheNewest(t *testing.T) {
	all := []string{"1.2.9", "1.10.0", "1.2.10", "2.0.0", "12.0.0"}
	for want, got := range map[string]string{"": "12.0.0", "1": "1.10.0", "1.2": "1.2.10", "1.2.9": "1.2.9", "3": "", "1.2.1": "", "x": ""} {
		if v := versions.Match(want, all); v != got {
			t.Errorf("%q: %q, want %q", want, v, got)
		}
	}
}

func TestStore(t *testing.T) {
	s := versions.Store{Dir: filepath.Join(t.TempDir(), "versions"), Program: "tool"}
	if all, err := s.List(); err != nil || len(all) != 0 {
		t.Fatal(all, err)
	}
	broken := errors.New("broken")
	fetch := func(fail error) func(context.Context, string, string) error {
		return func(_ context.Context, v, dir string) error {
			os.WriteFile(filepath.Join(dir, "tool"), []byte(v), 0o755)
			return fail
		}
	}
	if err := s.Install(context.Background(), "1.0.0", fetch(broken)); !errors.Is(err, broken) {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(s.Dir); len(left) != 0 {
		t.Fatalf("a failed install leaves %v", left)
	}
	for _, v := range []string{"1.9.0", "1.10.0"} {
		if err := s.Install(context.Background(), v, fetch(nil)); err != nil {
			t.Fatal(err)
		}
	}
	os.Mkdir(filepath.Join(s.Dir, ".new-123"), 0o755) // from an install that was killed
	if all, _ := s.List(); !slices.Equal(all, []string{"1.10.0", "1.9.0"}) {
		t.Fatal(all)
	}
	if b, err := os.ReadFile(filepath.Join(s.Path("1.9.0"), "tool")); err != nil || string(b) != "1.9.0" {
		t.Fatal(string(b), err)
	}
	if err := s.Remove("1.9.0"); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.List(); !slices.Equal(all, []string{"1.10.0"}) {
		t.Fatal(all)
	}
	if err := s.Install(context.Background(), "../evil", fetch(nil)); err == nil {
		t.Fatal("not a version")
	}
}
