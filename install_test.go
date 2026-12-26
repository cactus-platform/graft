package graft_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cactus-platform/graft/internal/fakegithub"
)

// install.sh puts Graft in a folder, and lets it install the CLI.
func TestInstallScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it is for macOS and Linux")
	}
	graft := "#!/bin/sh\necho \"graft: $*\"\n"
	gh := fakegithub.New(t, fakegithub.Build("v1.2.0", "graft", "1.2.0", "cactus", []byte(graft)))
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	run := func(path string, env ...string) (string, error) {
		c := exec.Command("sh", "install.sh")
		c.Env = append([]string{"HOME=" + home, "PATH=" + path, "GRAFT_RELEASES=" + gh.URL + "/me/graft/releases"}, env...)
		out, err := c.CombinedOutput()
		return string(out), err
	}
	path := os.Getenv("PATH")

	out, err := run(path)
	if err != nil || !strings.Contains(out, "graft: update") || !strings.Contains(out, "export PATH=") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "cactus")); string(b) != graft {
		t.Fatalf("%q", b)
	}
	if out, err := run(bin + ":" + path); err != nil || strings.Contains(out, "export PATH=") {
		t.Fatalf("again, now on the PATH: %v\n%s", err, out)
	}

	other := filepath.Join(home, "other")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "cactus"), []byte(graft), 0o755)
	if out, err := run(other + ":" + bin + ":" + path); err != nil || !strings.Contains(out, filepath.Join(other, "cactus")) {
		t.Fatalf("it must tell of a cactus that comes first: %v\n%s", err, out)
	}
	if out, err := run(path, "CACTUS_INSTALL_DIR="+filepath.Join(home, "my dir")); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, "my dir", "cactus")); err != nil {
		t.Fatal(err)
	}

	for name := range gh.Releases[0].Files {
		if name != "checksums.txt" {
			gh.Releases[0].Files[name] = []byte("damaged")
		}
	}
	if out, err := run(path); err == nil || !strings.Contains(out, "checksum") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "cactus")); string(b) != graft {
		t.Fatal("the old one must stay")
	}
	gh.Releases[0].Files["checksums.txt"] = []byte("00  graft_1.2.0_plan9_mips.tar.gz\n")
	if out, err := run(path); err == nil || !strings.Contains(out, "no build") {
		t.Fatalf("%v\n%s", err, out)
	}
}
