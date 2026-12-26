package graft_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cactus-platform/graft"
	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/internal/fakegithub"
	"github.com/cactus-platform/graft/source"
)

// The test program is also the tool that gets installed, and a Graft for it.
func TestMain(m *testing.M) {
	switch os.Getenv("GRAFT_TEST_AS") {
	case "tool":
		exe, _ := os.Executable()
		in, _ := io.ReadAll(os.Stdin)
		fmt.Printf("%s args=%s in=%s graft=%s\n", filepath.Base(filepath.Dir(exe)), strings.Join(os.Args[1:], ","), in, os.Getenv("TOOL_GRAFT"))
		if len(os.Args) > 1 && os.Args[1] == "fail" {
			os.Exit(7)
		}
		os.Exit(0)
	case "graft":
		os.Setenv("GRAFT_TEST_AS", "tool")
		cambium.Main(graft.New(config(os.Getenv("GRAFT_TEST_URL"))))
	}
	os.Exit(m.Run())
}

func config(url string) graft.Config {
	return graft.Config{
		Name:    "tool",
		Version: "1.0.0",
		Source:  source.GitHub{Repo: "me/tool", TagPrefix: "v", API: url, Web: url},
		Self:    source.GitHub{Repo: "me/graft", Name: "graft", TagPrefix: "graft/v", API: url, Web: url},
	}
}

type world struct {
	t   *testing.T
	gh  *fakegithub.Server
	cfg graft.Config
	env []string
	dir string
}

var self = func() []byte {
	exe, _ := os.Executable()
	b, _ := os.ReadFile(exe)
	return b
}()

func newWorld(t *testing.T, all ...string) *world {
	var rel []fakegithub.Release
	for _, v := range all {
		rel = append(rel, fakegithub.Build("v"+v, "tool", v, "tool", self))
	}
	gh := fakegithub.New(t, rel...)
	dir := t.TempDir()
	return &world{t, gh, config(gh.URL), []string{
		"GRAFT_TEST_AS=tool", "GRAFT_TEST_URL=" + gh.URL, "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"),
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "XDG_DATA_HOME=" + filepath.Join(dir, "data"), "LOCALAPPDATA=" + filepath.Join(dir, "data"),
	}, dir}
}

func (w *world) run(line string) (int, string, string) {
	w.t.Helper()
	var out, errs bytes.Buffer
	err := graft.New(w.cfg)(context.Background(), &cambium.Invocation{
		Args: strings.Fields(line), Env: w.env, In: strings.NewReader("input"), Out: &out, Err: &errs})
	return cambium.Code(err), out.String(), errs.String()
}

// want runs line, and checks its exit code and what is in its output.
func (w *world) want(line string, code int, said ...string) string {
	w.t.Helper()
	got, out, errs := w.run(line)
	if got != code {
		w.t.Fatalf("%s: exit code %d\n%s%s", line, got, out, errs)
	}
	for _, s := range said {
		if !strings.Contains(out+errs, s) {
			w.t.Fatalf("%s: %q is not in\n%s%s", line, s, out, errs)
		}
	}
	return out
}

func TestInstallsAVersionAndRunsIt(t *testing.T) {
	w := newWorld(t, "1.0.0")
	w.want("deploy", 1, "no version of tool is installed", "tool update")
	w.want("update 1.0.0", 0, "1.0.0")
	if w.gh.Asked != 0 {
		t.Fatal("a full version needs no list")
	}
	w.want("deploy -x --help", 0, "1.0.0 args=deploy,-x,--help in=input graft=1.0.0")
	w.want("fail", 7, "args=fail")
}

func TestUpdateChoosesTheVersion(t *testing.T) {
	w := newWorld(t, "1.0.0", "1.2.0", "1.2.1", "1.10.0", "2.0.0")
	for _, c := range [][2]string{{"update 1.2", "1.2.1"}, {"upgrade 1", "1.10.0"}, {"update", "2.0.0"}, {"use 1.2", "1.2.1"}, {"update 1.0.0", "1.0.0"}} {
		w.want(c[0], 0, c[1])
		w.want("x", 0, c[1]+" args=x")
	}
	w.want("update 3", 1, "no version 3")
	w.want("update 3.0.0", 1, "there is no tool 3.0.0")
	w.want("update latest", 2, `"latest"`)
	w.want("update 1 2", 2)
	w.want("update --what", 2, "--what")
	w.want("use", 2)
	w.want("use 2.0.1", 1, "tool use: tool 2.0.1 is not installed", "tool update 2.0.1")
	w.want("x", 0, "1.0.0 args=x")
}

func TestAnUpdateThatFailsChangesNothing(t *testing.T) {
	w := newWorld(t, "1.0.0", "1.1.0")
	for name := range w.gh.Releases[1].Files {
		if name != "checksums.txt" {
			w.gh.Releases[1].Files[name] = []byte("damaged")
		}
	}
	w.want("update 1.0.0", 0)
	w.want("update", 1, "checksum")
	w.want("x", 0, "1.0.0 args=x")
	if out := w.want("versions", 0); strings.Contains(out, "1.1.0") {
		t.Fatal(out)
	}
}

func TestWhatDecidesOnTheVersion(t *testing.T) {
	w := newWorld(t, "1.0.0", "1.1.0", "1.2.0")
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		w.want("update "+v, 0)
	}
	w.want("x", 0, "1.2.0 args=x")
	chosen := "1.1.0"
	w.cfg.Choose = func(context.Context, *cambium.Invocation) (string, error) { return chosen, nil }
	w.want("x", 0, "1.1.0 args=x")
	w.want("use 1.0.0", 0, "1.1.0 still comes first")
	env := w.env
	w.env = append(env, "TOOL_VERSION=1.0.0")
	w.want("x", 0, "1.0.0 args=x")
	w.env = append(env, "TOOL_VERSION=1.4.0")
	w.want("x", 1, "tool 1.4.0", "not installed", "tool update 1.4.0")
	w.env = append(env, "TOOL_VERSION=../x")
	w.want("x", 1, "$TOOL_VERSION")
	w.env = env
	chosen = ""
	w.want("x", 0, "1.0.0 args=x")
}

func TestVersions(t *testing.T) {
	w := newWorld(t, "1.0.0", "1.1.0", "1.2.0")
	w.want("update 1.0.0", 0)
	w.want("update 1.1.0", 0)
	if out := w.want("versions", 0); out != "* 1.1.0  default\n  1.0.0\n" {
		t.Fatalf("%q", out)
	}
	if out := w.want("versions --remote", 0); out != "  1.2.0\n* 1.1.0  installed, default\n  1.0.0  installed\n" {
		t.Fatalf("%q", out)
	}
	var list []struct {
		Version         string
		Installed, Used bool
		Default         bool
		Pins            []string
	}
	if err := json.Unmarshal([]byte(w.want("versions --json", 0)), &list); err != nil || len(list) != 2 || !list[0].Default || !list[0].Used || list[1].Default || !list[1].Installed {
		t.Fatalf("%+v %v", list, err)
	}
	w.want("uninstall 1.1.0", 1, "default")
	w.want("uninstall 1.0.0", 0, "1.0.0")
	w.want("uninstall 1.0.0", 1, "not installed")
	w.want("uninstall 1", 2)
	if out := newWorld(t).want("versions --json", 0); out != "[]\n" {
		t.Fatalf("%q", out)
	}
}

func TestAVersionWithoutItsProgramIsRepaired(t *testing.T) {
	w := newWorld(t, "1.0.0", "1.1.0")
	w.want("update 1.0.0", 0)
	program := "tool"
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	if err := os.Remove(filepath.Join(w.dir, "data", "tool", "versions", "1.0.0", program)); err != nil {
		t.Fatal(err)
	}
	w.want("x", 1, "tool 1.0.0 is not installed")
	w.want("versions", 0, "* 1.0.0  not installed, default")
	w.want("update 1.0.0", 0, "tool 1.0.0 installed")
	w.want("x", 0, "1.0.0 args=x")

	w.gh.Releases[1] = fakegithub.Build("v1.1.0", "tool", "1.1.0", "other", self)
	w.want("update", 1, "does not contain")
	w.want("x", 0, "1.0.0 args=x")
}

func TestNewNeedsANameAndASource(t *testing.T) {
	for _, cfg := range []graft.Config{{Name: "tool"}, {Source: source.GitHub{}}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted: %+v", cfg)
				}
			}()
			graft.New(cfg)
		}()
	}
}

func TestHelpOfItsCommands(t *testing.T) {
	w := newWorld(t)
	for _, c := range []string{"update", "use", "versions", "uninstall"} {
		w.want(c+" --help", 0, "tool "+c)
	}
}

func TestMiddlewareOfTheProject(t *testing.T) {
	w := newWorld(t)
	w.cfg.Middleware = []cambium.Middleware{cambium.Commands(map[string]cambium.Handler{
		"hello": func(context.Context, *cambium.Invocation) error { return errors.New("no") },
	})}
	w.want("hello", 1, "tool: no\n")
}

// The real program: it replaces its process, and itself.
func TestTheProgramUpdatesItself(t *testing.T) {
	w := newWorld(t, "1.0.0")
	w.gh.Releases = append(w.gh.Releases, fakegithub.Build("graft/v1.1.0", "graft", "1.1.0", "tool", append(bytes.Clone(self), "newer"...)))
	bin := filepath.Join(w.dir, "bin")
	exe := filepath.Join(bin, "tool")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	os.Mkdir(bin, 0o755)
	if err := os.WriteFile(exe, self, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, int) {
		c := exec.Command(exe, args...)
		c.Env = append(w.env, "GRAFT_TEST_AS=graft")
		c.Stdin = strings.NewReader("piped")
		out, _ := c.CombinedOutput()
		return string(out), c.ProcessState.ExitCode()
	}
	if out, code := run("update"); code != 0 {
		t.Fatal(out)
	}
	if out, code := run("fail", "a b"); code != 7 || !strings.Contains(out, "1.0.0 args=fail,a b in=piped graft=1.0.0") {
		t.Fatal(code, out)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		os.Chmod(bin, 0o555)
		out, code := run("update", "graft")
		os.Chmod(bin, 0o755)
		if b, _ := os.ReadFile(exe); code != 1 || !strings.Contains(out, "nothing was changed") || !bytes.Equal(b, self) {
			t.Fatal(code, out)
		}
	}
	if out, code := run("update", "graft"); code != 0 || !strings.Contains(out, "1.1.0") {
		t.Fatal(code, out)
	}
	if b, _ := os.ReadFile(exe); !bytes.HasSuffix(b, []byte("newer")) {
		t.Fatal("not replaced")
	}
	w.gh.Releases = w.gh.Releases[:1]
	w.gh.Releases = append(w.gh.Releases, fakegithub.Release{Tag: "graft/v1.0.0"})
	w.want("update graft", 0, "is the latest")
	w.want("update graft 1.0.0", 2)
}
