package source_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/cactus-platform/graft/internal/fakegithub"
	"github.com/cactus-platform/graft/source"
)

func TestVersionsOnlyListsReleasesOfThisPart(t *testing.T) {
	var all []fakegithub.Release
	for i := range 120 { // more than a page
		all = append(all, fakegithub.Release{Tag: fmt.Sprintf("sdk/go/v1.%d.0", i)})
	}
	all = append(all,
		fakegithub.Release{Tag: "cli/v1.0.0"}, fakegithub.Release{Tag: "cli/v1.10.0"}, fakegithub.Release{Tag: "cli/v1.9.0"},
		fakegithub.Release{Tag: "cli/v2.0.0", Prerelease: true}, fakegithub.Release{Tag: "cli/v3.0.0", Draft: true},
		fakegithub.Release{Tag: "cli/v4.0.0-rc.1"}, fakegithub.Release{Tag: "v9.0.0"})
	gh := fakegithub.New(t, all...)
	got, err := source.GitHub{Repo: "me/tool", TagPrefix: "cli/v", API: gh.URL}.Versions(context.Background())
	if want := []string{"1.10.0", "1.9.0", "1.0.0"}; err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
}

func TestFetch(t *testing.T) {
	good := fakegithub.Build("v1.0.0", "tool", "1.0.0", "tool", []byte("program"))
	bad := fakegithub.Build("v1.1.0", "tool", "1.1.0", "tool", []byte("program"))
	for name := range bad.Files {
		if name != "checksums.txt" {
			bad.Files[name] = append(bad.Files[name], 'x')
		}
	}
	gh := fakegithub.New(t, good, bad, fakegithub.Release{Tag: "v1.2.0", Files: map[string][]byte{"checksums.txt": []byte("00  tool_1.2.0_plan9_mips.tar.gz\n")}})
	src := source.GitHub{Repo: "me/tool", TagPrefix: "v", Web: gh.URL}

	dir := t.TempDir()
	if err := src.Fetch(context.Background(), "1.0.0", dir); err != nil {
		t.Fatal(err)
	}
	name := "tool"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != "program" {
		t.Fatal(string(b), err)
	}
	for v, want := range map[string]string{
		"1.1.0": "checksum",
		"1.2.0": "no build for " + runtime.GOOS + "/" + runtime.GOARCH,
		"1.3.0": "there is no tool 1.3.0",
	} {
		dir := t.TempDir()
		if err := src.Fetch(context.Background(), v, dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", v, err)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s leaves %v", v, left)
		}
	}
}

func TestAnInterruptedDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "checksums.txt") {
			for _, end := range []string{".tar.gz", ".zip"} {
				fmt.Fprintf(w, "00  tool_1.0.0_%s_%s%s\n", runtime.GOOS, runtime.GOARCH, end)
			}
			return
		}
		w.Header().Set("Content-Length", "1000")
		w.Write([]byte("half"))
	}))
	defer srv.Close()
	err := source.GitHub{Repo: "me/tool", TagPrefix: "v", Web: srv.URL}.Fetch(context.Background(), "1.0.0", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatal(err)
	}
}
