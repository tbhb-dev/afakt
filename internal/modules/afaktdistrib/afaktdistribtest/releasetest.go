// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktdistribtest publishes releases for tests: a signed list of them, and a
// registry with their bundles.
package afaktdistribtest

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

// Site is where releases come from. The registry's transport also reaches the list.
type Site struct {
	*vmimagetest.Registry

	List string // The address of the signed list.
	Root []byte // The list's first root file.
	// Authority is the certificate of both servers, for another process.
	Authority []byte
	// Age is how long ago Publish signs the list.
	Age time.Duration
	// Version overrides the generated release version when set.
	Version string

	folder string
	key    ed25519.PrivateKey
	last   int64
}

// New starts a site without releases.
func New(tb testing.TB) *Site {
	tb.Helper()

	folder := tb.TempDir()
	rootFile := filepath.Join(tb.TempDir(), "root.json")
	_, rootKey, rootErr := ed25519.GenerateKey(nil)
	_, key, keyErr := ed25519.GenerateKey(nil)
	created := at(time.Now()).CreateRoot(rootFile, rootKey, key)
	root, readErr := os.ReadFile(rootFile) //nolint:gosec // The test's own file.

	err := errors.Join(rootErr, keyErr, created, readErr)
	if err != nil {
		tb.Fatal(err)
	}

	server := httptest.NewTLSServer(http.FileServer(http.Dir(folder)))
	tb.Cleanup(server.Close)

	var certificate pem.Block

	certificate.Type, certificate.Bytes = "CERTIFICATE", server.Certificate().Raw

	return &Site{
		Registry: vmimagetest.New(tb), List: server.URL, Root: root,
		Authority: pem.EncodeToMemory(&certificate),
		folder:    folder, key: key, last: 0, Age: 0, Version: "",
	}
}

// Answer answers request as the site's servers do, without a connection, so that
// a test can run on the clock of synctest.
func (s *Site) Answer(request *http.Request) *http.Response {
	answer := httptest.NewRecorder()

	handler := http.Handler(s.Registry)
	if request.URL.Host != s.Host() {
		handler = http.FileServer(http.Dir(s.folder))
	}

	handler.ServeHTTP(answer, request)

	return answer.Result()
}

// Next is the version that Publish lists next.
func (s *Site) Next() string { return fmt.Sprintf("v0.1.0-dev.%d+%07x", s.last+1, s.last+1) }

// Publish lists the next release for every system, with files in its bundle by
// name. [Verifier] accepts it unless forged.
func (s *Site) Publish(tb testing.TB, files map[string]string, forged bool) release.Release {
	tb.Helper()

	listed := release.Release{
		Version:  cmp.Or(s.Version, s.Next()),
		Sequence: s.last + 1,
		Commit:   fmt.Sprintf("%040x", s.last+1),
		Identity: "x", Platforms: map[string]release.Platform{},
	}
	s.last++

	bundle := s.Put("application/gzip", pack(tb, files))
	proof := s.Put("application/json", fmt.Appendf(nil, "%s %t", bundle.Digest, forged))

	for _, platform := range []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"} {
		title := "afakt-" + platform + ".tar.gz"
		bundle.Annotations = map[string]string{ocispec.AnnotationTitle: title}
		proof.Annotations = map[string]string{ocispec.AnnotationTitle: title + ".sigstore.json"}
		manifest := s.Manifest(tb, proof, bundle, proof)
		listed.Platforms[platform] = release.Platform{
			Address: s.Host() + "/test/bundle@" + manifest.Digest.String(),
			Digest:  bundle.Digest.String(), Size: bundle.Size,
		}
	}

	_, left, err := at(time.Now().Add(-s.Age)).Publish(s.folder, s.Root, s.key, listed)

	err = errors.Join(append(left, err)...)
	if err != nil {
		tb.Fatal(err)
	}

	return listed
}

var errForged = errors.New("wrong signature")

// Verifier takes the place of the check of a Sigstore signature.
type Verifier struct{}

// Verify accepts the proof that [Site.Publish] made for the listed digest.
func (Verifier) Verify(
	_ context.Context, listed release.Release, platform string, signature []byte,
) error {
	if string(signature) != listed.Platforms[platform].Digest+" false" {
		return errForged
	}

	return nil
}

func pack(tb testing.TB, files map[string]string) []byte {
	tb.Helper()

	const runs, reads = 0o755, 0o644

	var archive bytes.Buffer

	// Store without compressing: a bundle holds Go binaries, and the race detector slows deflate.
	zipped, zipErr := gzip.NewWriterLevel(&archive, gzip.NoCompression)
	writer := tar.NewWriter(zipped)

	for name, content := range files {
		//nolint:exhaustruct_v5 // The rest of a header stays empty.
		header := tar.Header{
			Name: name, Typeflag: tar.TypeReg, Mode: runs, Size: int64(len(content)),
			Format: tar.FormatUSTAR,
		}
		if name == "LICENSE" || name == "version" {
			header.Mode = reads
		}

		err := writer.WriteHeader(&header)
		if err == nil {
			_, err = io.WriteString(writer, content)
		}

		if err != nil {
			tb.Fatal(err)
		}
	}

	err := errors.Join(zipErr, writer.Close(), zipped.Close())
	if err != nil {
		tb.Fatal(err)
	}

	return archive.Bytes()
}
