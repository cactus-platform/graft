// Package fakegithub is a GitHub with releases, for tests.
package fakegithub

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

// Release is one release. Its files are by name.
type Release struct {
	Tag               string
	Draft, Prerelease bool
	Files             map[string][]byte
}

// Server serves the releases of any repository, of which the first is the
// latest. Asked counts the lists.
type Server struct {
	URL      string
	Releases []Release
	Asked    int
}

// New starts a Server that ends with the test.
func New(t testing.TB, releases ...Release) *Server {
	s := &Server{Releases: releases}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/repos/") {
		s.Asked++
		list := []map[string]any{}
		var page int
		fmt.Sscan(r.URL.Query().Get("page"), &page)
		for i, rel := range s.Releases {
			if i/100 == page-1 {
				list = append(list, map[string]any{"tag_name": rel.Tag, "draft": rel.Draft, "prerelease": rel.Prerelease})
			}
		}
		json.NewEncoder(w).Encode(list)
		return
	}
	_, rest, _ := strings.Cut(r.URL.Path, "/releases/download/")
	if _, name, ok := strings.Cut(r.URL.Path, "/releases/latest/download/"); ok && len(s.Releases) > 0 {
		rest = s.Releases[0].Tag + "/" + name
	}
	for _, rel := range s.Releases {
		if name, ok := strings.CutPrefix(rest, rel.Tag+"/"); ok && rel.Files[name] != nil {
			w.Write(rel.Files[name])
			return
		}
	}
	http.NotFound(w, r)
}

// Build makes a release with program for this system, as the file name asset is
// for tool, and inside is the name of the program.
func Build(tag, tool, version, inside string, program []byte) Release {
	base := fmt.Sprintf("%s_%s_%s_%s", tool, version, runtime.GOOS, runtime.GOARCH)
	var b bytes.Buffer
	if runtime.GOOS == "windows" {
		base += ".zip"
		z := zip.NewWriter(&b)
		f, _ := z.Create(inside + ".exe")
		f.Write(program)
		z.Close()
	} else {
		base += ".tar.gz"
		z, _ := gzip.NewWriterLevel(&b, gzip.NoCompression)
		w := tar.NewWriter(z)
		w.WriteHeader(&tar.Header{Name: inside, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(program))})
		w.Write(program)
		w.Close()
		z.Close()
	}
	return Release{Tag: tag, Files: map[string][]byte{
		base:            b.Bytes(),
		"checksums.txt": fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(b.Bytes()), base),
	}}
}
