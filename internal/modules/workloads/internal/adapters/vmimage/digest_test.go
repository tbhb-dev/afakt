// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

// Safety: a tag answers with what it names now, also after it moved, and nothing
// but the manifest's description is asked for, without a sign-in.
func TestDigest(t *testing.T) {
	t.Parallel()

	registry := vmimagetest.New(t)
	first := registry.Manifest(t, registry.Put(ocispec.MediaTypeImageLayer, []byte("one")))
	second := registry.Manifest(t, registry.Put(ocispec.MediaTypeImageLayer, []byte("two")))

	var fetcher vmimage.Fetcher

	fetcher.Transport = registry.Transport() // No cache: it mustn't read one.
	reference := registry.Host() + "/test/image:latest"

	var signedIn []string

	registry.SetIntercept(func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		if got := req.Header.Get("Authorization"); got != "" {
			signedIn = append(signedIn, got)
		}

		return false
	})

	for _, want := range []ocispec.Descriptor{first, second} {
		registry.Tag("test/image", "latest", want)

		got, err := fetcher.Digest(t.Context(), reference)
		if err != nil || got != want.Digest.String() {
			t.Fatalf("digest %q, %v, want %s", got, err, want.Digest)
		}
	}

	if len(registry.Downloads()) != 0 || len(signedIn) != 0 {
		t.Errorf("downloaded %v, signed in with %v", registry.Downloads(), signedIn)
	}
}

// Safety: a reference with a digest asks nobody.
func TestDigestInTheReference(t *testing.T) {
	t.Parallel()

	var fetcher vmimage.Fetcher // Without a transport, a request would leave this test.

	sum := "sha256:" + strings.Repeat("a", 64)

	got, err := fetcher.Digest(t.Context(), "registry.invalid/tools:v1@"+sum)
	if err != nil || got != sum {
		t.Errorf("digest %q, %v", got, err)
	}
}

// Safety: a reference that the registry doesn't have, doesn't show, or can't be
// asked about, gets no digest, and the error says which.
func TestDigestRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		status int
		want   error
	}{
		"missing":   {http.StatusNotFound, workloads.ErrImageNotFound},
		"private":   {http.StatusForbidden, workloads.ErrImageRefused},
		"signed in": {http.StatusUnauthorized, workloads.ErrImageRefused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			registry := vmimagetest.New(t)
			registry.Tag("test/image", "latest",
				registry.Put(ocispec.MediaTypeImageManifest, []byte("{}")))
			registry.SetIntercept(func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
				writer.WriteHeader(test.status)

				return true
			})

			var fetcher vmimage.Fetcher

			fetcher.Transport = registry.Transport()

			got, err := fetcher.Digest(t.Context(), registry.Host()+"/test/image:latest")
			if got != "" || !errors.Is(err, test.want) {
				t.Errorf("digest %q, %v, want %v", got, err, test.want)
			}
		})
	}
}

// Safety: a registry that doesn't answer gives no digest.
func TestDigestUnreachable(t *testing.T) {
	t.Parallel()

	registry := vmimagetest.New(t)

	var fetcher vmimage.Fetcher

	fetcher.Transport = registry.Transport()
	reference := registry.Host() + "/test/image:latest"

	registry.Close()

	got, err := fetcher.Digest(t.Context(), reference)
	if got != "" || err == nil || !strings.Contains(err.Error(), "image-registry-unreachable") {
		t.Errorf("digest %q, %v", got, err)
	}
}

// Safety: an unreadable reference is refused without repeating it.
func TestDigestUnreadable(t *testing.T) {
	t.Parallel()

	var fetcher vmimage.Fetcher

	for _, bad := range []string{
		"https://user:hunter2@host/x",
		"Upper/Case",
		"tools@sha512:" + strings.Repeat("a", 128),
	} {
		_, err := fetcher.Digest(t.Context(), bad)
		if !errors.Is(err, workloads.ErrImageReference) ||
			strings.Contains(err.Error(), "hunter2") {
			t.Errorf("Digest(%q): %v", bad, err)
		}
	}
}

// The short names mean the published base images, and any other reference is read
// as Docker reads it. A worker pulls that repository at the recorded digest, never
// the tag.
func TestLocationAndByDigest(t *testing.T) {
	t.Parallel()

	const (
		alpine = "ghcr.io/tbhb-dev/afakt-base-alpine"
		ubuntu = "ghcr.io/tbhb-dev/afakt-base-ubuntu"
	)

	sum := "sha256:" + strings.Repeat("b", 64)
	other := "sha256:" + strings.Repeat("c", 64)

	for written, want := range map[string]struct{ location, repository string }{
		"":                           {alpine + ":latest", alpine},
		"alpine":                     {alpine + ":latest", alpine},
		"base-alpine":                {alpine + ":latest", alpine},
		workloads.DefaultImage:       {alpine + ":latest", alpine},
		"ubuntu":                     {ubuntu + ":latest", ubuntu},
		"base-ubuntu":                {ubuntu + ":latest", ubuntu},
		"alpine:3.22":                {"docker.io/library/alpine:3.22", "docker.io/library/alpine"},
		"debian:stable":              {"docker.io/library/debian:stable", "docker.io/library/debian"},
		"debian":                     {"docker.io/library/debian:latest", "docker.io/library/debian"},
		"localhost:5000/a/b:v1":      {"localhost:5000/a/b:v1", "localhost:5000/a/b"},
		"example.test/a:v1@" + other: {"example.test/a@" + other, "example.test/a"},
	} {
		location, err := vmimage.Location(written)
		if err != nil || location != want.location {
			t.Errorf("Location(%q) = %q, %v, want %q", written, location, err, want.location)
		}

		pinned, err := vmimage.ByDigest(written, sum)
		if err != nil || pinned != want.repository+"@"+sum {
			t.Errorf("ByDigest(%q) = %q, %v", written, pinned, err)
		}
	}

	_, err := vmimage.ByDigest("Upper/Case", sum)
	if !errors.Is(err, workloads.ErrImageReference) {
		t.Errorf("an unreadable reference: %v", err)
	}
}
