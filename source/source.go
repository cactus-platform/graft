// Package source is where the versions of a program come from.
package source

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/cactus-platform/graft/internal/archive"
	"github.com/cactus-platform/graft/internal/versions"
)

// Source has the versions of one program.
type Source interface {
	// Versions lists the stable versions, as X.Y.Z, in any order.
	Versions(ctx context.Context) ([]string, error)
	// Fetch puts the files of a version for this system into dir, which exists
	// and is empty. The program is directly in it, named after the tool, with
	// .exe on Windows. What it leaves there when it fails is thrown away.
	Fetch(ctx context.Context, version, dir string) error
}

// GitHub takes versions from the releases of a repository. A release has the
// tag TagPrefix + version, a checksums.txt as sha256sum writes it, and one
// archive for each system: name_version_os_arch.tar.gz, or .zip for Windows.
type GitHub struct {
	Repo      string // owner/name
	TagPrefix string // such as "v"; releases with other tags are ignored
	Name      string // at the start of the archives; the name of the repository if empty

	HTTP     *http.Client // optional
	API, Web string       // optional, for GitHub Enterprise or tests
}

var client = &http.Client{Transport: func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second // downloads themselves may take long
	return t
}()}

var errNotFound = errors.New("not found")

func (g GitHub) get(ctx context.Context, url string, most int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := cmp.Or(g.HTTP, client).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 404:
		return nil, errNotFound
	case resp.StatusCode == 429, resp.StatusCode == 403 && resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, errors.New("GitHub limits how often its lists can be read: try again later, or give a full version")
	case resp.StatusCode != 200:
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err != nil {
		return nil, fmt.Errorf("the download of %s was interrupted: %w", path.Base(req.URL.Path), err)
	}
	if int64(len(b)) > most {
		return nil, fmt.Errorf("%s is too large", path.Base(req.URL.Path))
	}
	return b, nil
}

// Versions lists the releases that are neither drafts nor prereleases, the
// newest first.
func (g GitHub) Versions(ctx context.Context) ([]string, error) {
	const perPage = 100
	var all []string
	for page := 1; ; page++ {
		b, err := g.get(ctx, fmt.Sprintf("%s/repos/%s/releases?per_page=%d&page=%d", cmp.Or(g.API, "https://api.github.com"), g.Repo, perPage, page), 64<<20)
		if err != nil {
			return nil, fmt.Errorf("cannot list the releases of %s: %w", g.Repo, err)
		}
		var list []struct {
			Tag        string `json:"tag_name"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
		}
		if err := json.Unmarshal(b, &list); err != nil {
			return nil, fmt.Errorf("cannot read the releases of %s: %w", g.Repo, err)
		}
		for _, r := range list {
			if v, ok := strings.CutPrefix(r.Tag, g.TagPrefix); ok && !r.Draft && !r.Prerelease && versions.Valid(v) {
				all = append(all, v)
			}
		}
		if len(list) < perPage {
			break
		}
	}
	slices.SortFunc(all, func(a, b string) int { return versions.Compare(b, a) })
	return all, nil
}

// Fetch downloads the archive of a version, checks it against checksums.txt, and
// unpacks it. That finds damage; it does not protect from a forged release.
func (g GitHub) Fetch(ctx context.Context, version, dir string) error {
	name := cmp.Or(g.Name, path.Base(g.Repo))
	if !versions.Valid(version) {
		return fmt.Errorf("%q is not a version such as 1.2.0", version)
	}
	from := fmt.Sprintf("%s/%s/releases/download/%s%s/", cmp.Or(g.Web, "https://github.com"), g.Repo, g.TagPrefix, version)
	sums, err := g.get(ctx, from+"checksums.txt", 1<<20)
	if errors.Is(err, errNotFound) {
		return fmt.Errorf("there is no %s %s", name, version)
	}
	if err != nil {
		return err
	}
	file := fmt.Sprintf("%s_%s_%s_%s", name, version, runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		file += ".zip"
	} else {
		file += ".tar.gz"
	}
	want := ""
	for lines := bufio.NewScanner(bytes.NewReader(sums)); lines.Scan(); {
		if f := strings.Fields(lines.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			want = f[0]
		}
	}
	if want == "" {
		return fmt.Errorf("%s %s has no build for %s/%s", name, version, runtime.GOOS, runtime.GOARCH)
	}
	data, err := g.get(ctx, from+file, 1<<30)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(data); !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
		return fmt.Errorf("%s does not match its checksum: nothing was installed", file)
	}
	return archive.Unpack(file, data, dir)
}
