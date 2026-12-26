package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cactus-platform/saguaro/sdk/go/profile"

	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/internal/fakegithub"
)

// The test program is also the CLI that gets installed.
func TestMain(m *testing.M) {
	if os.Getenv("CACTUS_TEST_CLI") != "" {
		exe, _ := os.Executable()
		fmt.Printf("cli %s: %s\n", filepath.Base(filepath.Dir(exe)), strings.Join(os.Args[1:], " "))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type world struct {
	t       *testing.T
	h       cambium.Handler
	env     []string
	answer  string // of the platform staging, to GET /api/v1/version
	auth    string // what it was sent
	staging string
}

func newWorld(t *testing.T) *world {
	exe, _ := os.Executable()
	self, _ := os.ReadFile(exe)
	var rel []fakegithub.Release
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		rel = append(rel, fakegithub.Build("cli/v"+v, "cactus", v, "cactus", self))
	}
	gh := fakegithub.New(t, rel...)
	w := &world{t: t, h: handler(gh.URL, gh.URL)}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.auth = r.Header.Get("Authorization")
		if w.answer == "" || r.URL.Path != "/api/v1/version" {
			http.NotFound(rw, r)
			return
		}
		fmt.Fprint(rw, w.answer)
	}))
	t.Cleanup(srv.Close)
	w.staging = srv.URL
	dir := t.TempDir()
	w.env = []string{"CACTUS_TEST_CLI=1", "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"),
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "XDG_DATA_HOME=" + filepath.Join(dir, "data")}
	cfg := profile.Config{Current: "home", Profiles: map[string]profile.Profile{
		"home":    {API: "https://home.example", Token: "tok-home"},
		"staging": {API: srv.URL + "/", Token: "tok-staging"},
	}}
	if err := cfg.Save(filepath.Join(dir, "config", "cactus", "config.json")); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) want(line string, code int, said ...string) {
	w.t.Helper()
	var out bytes.Buffer
	err := w.h(context.Background(), &cambium.Invocation{Args: strings.Fields(line), Env: w.env, In: strings.NewReader(""), Out: &out, Err: &out})
	if got := cambium.Code(err); got != code {
		w.t.Fatalf("%s: exit code %d\n%s", line, got, &out)
	}
	for _, s := range said {
		if !strings.Contains(out.String(), s) {
			w.t.Fatalf("%s: %q is not in\n%s", line, s, &out)
		}
	}
}

func TestAPlatformHasAVersionOfItsOwn(t *testing.T) {
	w := newWorld(t)
	w.want("update", 0, "using 1.2.0 by default")
	w.want("update 1.0.0 --profile staging", 0, "using 1.0.0 for "+w.staging)

	w.want("deploy", 0, "cli 1.2.0: deploy")
	w.want("deploy --profile staging", 0, "cli 1.0.0: deploy --profile staging")
	w.want("--profile=staging deploy", 0, "cli 1.0.0: --profile=staging deploy")
	w.want("deploy --api "+w.staging, 0, "cli 1.0.0:")
	w.want("run -- --profile staging", 0, "cli 1.2.0: run -- --profile staging")
	env := w.env
	w.env = append(env, "CACTUS_PROFILE=staging")
	w.want("deploy", 0, "cli 1.0.0:")
	w.want("deploy --profile home", 0, "cli 1.2.0:")
	w.want("use 1.2.0", 0, "by default", "1.0.0 still comes first")
	w.env = append(env, "CACTUS_API="+w.staging)
	w.want("deploy", 0, "cli 1.0.0:")
	w.env = append(env, "CACTUS_PROFILE=staging", "CACTUS_VERSION=1.2.0")
	w.want("deploy", 0, "cli 1.2.0:")
	w.env = env

	w.want("uninstall 1.0.0", 1, "in use", w.staging)
	w.want("versions", 0, "* 1.2.0  default\n  1.0.0  "+w.staging)
	w.want("--profile staging use default", 0, "using the default for "+w.staging)
	w.want("deploy --profile staging", 0, "cli 1.2.0:")
	w.want("uninstall 1.0.0", 0)
}

func TestProblemsWithTheProfileAreLeftToTheCLI(t *testing.T) {
	w := newWorld(t)
	w.want("update", 0)
	w.want("login --profile new --api https://new.example", 0, "cli 1.2.0: login")
	w.want("deploy --profile nope", 0, "cli 1.2.0:")
	w.want("deploy --api nope", 0, "cli 1.2.0:")
	w.want("deploy --profile", 0, "cli 1.2.0:")
	w.want("use 1.2.0 --profile nope", 1, `no profile "nope"`)
	w.want("use 1.2.0 --profile", 2, "--profile")
	w.want("versions --profile staging", 2, "--profile")
}

func TestTheHintInstallsForTheSamePlatform(t *testing.T) {
	w := newWorld(t)
	w.want("update", 0)
	hint := "cactus update 1.0.0 --api " + w.staging
	w.want("use 1.0.0 --profile staging", 1, hint)
	w.want("update 1.0.0 --profile staging", 0)
	for _, e := range w.env {
		if dir, ok := strings.CutPrefix(e, "XDG_DATA_HOME="); ok {
			os.RemoveAll(filepath.Join(dir, "cactus", "versions", "1.0.0"))
		}
	}
	w.want("deploy --profile staging", 1, hint)
	w.want("versions", 0, "1.0.0  not installed, "+w.staging)
	w.want(strings.TrimPrefix(hint, "cactus "), 0)
	w.want("deploy --profile staging", 0, "cli 1.0.0:")
	w.want("deploy", 0, "cli 1.2.0:")
	w.want("--token x use 1.2.0", 0, "by default")
}

func TestUpdateFromTheAPI(t *testing.T) {
	w := newWorld(t)
	w.want("update", 0)
	w.want("update --from-api --profile staging", 1, "does not recommend")
	for _, bad := range []string{`{"data":{"cli":{"recommended":"https://evil.example/x"}}}`, `{"data":{"cli":{"recommended":"1.1"}}}`, `{"data":{}}`, `<html>`} {
		w.answer = bad
		w.want("update --from-api --profile staging", 1)
	}
	w.want("deploy --profile staging", 0, "cli 1.2.0:")

	w.answer = `{"data":{"version":"0.1.0","cli":{"recommended":"1.1.0"}}}`
	w.auth = "nothing"
	w.want("update --from-api --profile staging", 0, "cactus 1.1.0 installed", "using 1.1.0 for "+w.staging)
	if w.auth != "" {
		t.Fatalf("a token was sent: %s", w.auth)
	}
	w.want("deploy --profile staging", 0, "cli 1.1.0:")
	w.want("deploy", 0, "cli 1.2.0:")
	w.want("update --from-api 1.0.0", 2)
	w.want("update --from-api graft", 2)
	w.want("use --from-api", 2)
	w.want("update graft --profile staging", 2)
	w.want("update --help", 0, "--from-api", "--profile")
}

// What others can import must not pull in anything of Cactus.
func TestThePublicPackagesDoNotKnowCactus(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "github.com/cactus-platform/graft", "github.com/cactus-platform/graft/cambium", "github.com/cactus-platform/graft/source").Output()
	if err != nil || len(out) == 0 || strings.Contains(string(out), "saguaro") {
		t.Fatalf("%v\n%s", err, out)
	}
}
