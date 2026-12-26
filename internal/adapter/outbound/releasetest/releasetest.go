// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasetest publishes releases for tests: a signed list of them, and a
// registry with their bundles.
package releasetest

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

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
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
	created := releaselist.CreateRoot(rootFile, rootKey, key, time.Now())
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

// Next is the version that Publish lists next.
func (s *Site) Next() string { return fmt.Sprintf("v0.1.0-dev.%d+%07x", s.last+1, s.last+1) }

// Publish lists the next release for every system, with files in its bundle by
// name. [Verify] accepts it unless forged.
func (s *Site) Publish(tb testing.TB, files map[string]string, forged bool) releaselist.Release {
	tb.Helper()

	release := releaselist.Release{
		Version:  cmp.Or(s.Version, s.Next()),
		Sequence: s.last + 1,
		Commit:   fmt.Sprintf("%040x", s.last+1),
		Identity: "x", Platforms: map[string]releaselist.Platform{},
	}
	s.last++

	bundle := s.Put("application/gzip", pack(tb, files))
	proof := s.Put("application/json", fmt.Appendf(nil, "%s %t", bundle.Digest, forged))

	for _, platform := range []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"} {
		title := "afakt-" + platform + ".tar.gz"
		bundle.Annotations = map[string]string{ocispec.AnnotationTitle: title}
		proof.Annotations = map[string]string{ocispec.AnnotationTitle: title + ".sigstore.json"}
		manifest := s.Manifest(tb, proof, bundle, proof)
		release.Platforms[platform] = releaselist.Platform{
			Address: s.Host() + "/test/bundle@" + manifest.Digest.String(),
			Digest:  bundle.Digest.String(), Size: bundle.Size,
		}
	}

	_, left, err := releaselist.Publish(s.folder, s.Root, s.key, release, time.Now().Add(-s.Age))

	err = errors.Join(append(left, err)...)
	if err != nil {
		tb.Fatal(err)
	}

	return release
}

var errForged = errors.New("wrong signature")

// Verify takes the place of the check of a Sigstore signature.
func Verify(
	_ context.Context, release releaselist.Release, platform string, signature []byte, _ string,
) error {
	if string(signature) != release.Platforms[platform].Digest+" false" {
		return errForged
	}

	return nil
}

func pack(tb testing.TB, files map[string]string) []byte {
	tb.Helper()

	const runs, reads = 0o755, 0o644

	var archive bytes.Buffer

	// Fast, because a bundle can have a program, and the race detector slows this.
	zipped, zipErr := gzip.NewWriterLevel(&archive, gzip.BestSpeed)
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
