package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallSwitchAndRemove(t *testing.T) {
	dir := t.TempDir()
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	build := func(to, pkg string, args ...string) {
		c := exec.Command("go", append(append([]string{"build"}, args...), "-o", to, pkg)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	mytool := filepath.Join(dir, "mytool"+exe)
	build(mytool, ".")
	for _, v := range []string{"1.0.0", "1.1.0"} {
		build(filepath.Join(dir, "releases", v, "mytool"+exe), "./tool", "-ldflags", "-X main.version="+v)
	}
	for _, step := range [][2]string{
		{"update 1.0.0", "using 1.0.0 by default"},
		{"hello", "mytool 1.0.0"},
		{"update", "using 1.1.0 by default"},
		{"hello", "mytool 1.1.0"},
		{"use 1.0", "using 1.0.0 by default"},
		{"hello", "mytool 1.0.0"},
		{"uninstall 1.1.0", "mytool 1.1.0 uninstalled"},
		{"versions", "* 1.0.0  default"},
	} {
		c := exec.Command(mytool, strings.Fields(step[0])...)
		c.Env = append(os.Environ(), "MYTOOL_RELEASES="+filepath.Join(dir, "releases"),
			"XDG_CONFIG_HOME="+filepath.Join(dir, "config"), "XDG_DATA_HOME="+filepath.Join(dir, "data"))
		if out, err := c.CombinedOutput(); err != nil || !strings.Contains(string(out), step[1]) {
			t.Fatalf("%s: %v\n%s", step[0], err, out)
		}
	}
}
