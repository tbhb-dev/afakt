// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage //nolint:testpackage // The core of a fetch is unexported.

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

// publish starts a registry that holds one manifest with one layer, "layer".
func publish(t *testing.T) (*vmimagetest.Registry, Fetcher, string, ocispec.Descriptor) {
	t.Helper()

	registry := vmimagetest.New(t)
	layer := registry.Put(ocispec.MediaTypeImageLayer, []byte("layer"))
	registry.Tag("test/image", "latest", registry.Manifest(t, layer, layer))

	var fetcher Fetcher

	fetcher.Cache, fetcher.Transport = t.TempDir(), registry.Transport()

	return registry, fetcher, registry.Host() + "/test/image:latest", layer
}

// get fetches the manifest of reference and then its layer.
func get(t *testing.T, fetcher Fetcher, reference string) error {
	t.Helper()

	puller, err := fetcher.open(reference)
	if err != nil {
		return err
	}

	var manifest ocispec.Manifest

	dest := filepath.Join(t.TempDir(), "blob")

	desc, err := puller.resolve(t.Context())
	if err == nil {
		err = puller.document(t.Context(), desc, dest, &manifest)
	}

	if err == nil {
		puller.total = manifest.Layers[0].Size
		err = puller.place(t.Context(), manifest.Layers[0], false, dest)
	}

	return err
}

// The layer resumes a partial file, a second fetch downloads nothing, and a
// registry that's gone is named as such.
func TestFetchCore(t *testing.T) {
	t.Parallel()

	registry, fetcher, reference, layer := publish(t)
	partial := filepath.Join(fetcher.Cache, "partial", layer.Digest.Encoded())

	var asked string

	registry.Intercept = func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		asked += req.Header.Get("Range")

		return false
	}

	err := errors.Join(os.MkdirAll(filepath.Dir(partial), privateDir),
		os.WriteFile(partial, []byte("la"), privateFile),
		get(t, fetcher, reference), get(t, fetcher, reference))
	if err != nil || len(registry.Downloads()) != 3 || asked != "bytes=2-4" {
		t.Fatalf("fetch: %v, %v, range %q", err, registry.Downloads(), asked)
	}

	registry.Close()

	err = get(t, fetcher, reference)
	// A command prints only what comes after the fault's name.
	hint := "image-registry-unreachable: " + registry.Host() + ": the registry can't be reached ("
	if err == nil || !strings.Contains(err.Error(), hint) ||
		!strings.Contains(err.Error(), "resolved to sha256:") {
		t.Fatalf("unreachable: %v", err)
	}
}

// Errors keep neither a password, a signed URL nor the registry's words.
func TestFetchHidesCredentials(t *testing.T) {
	t.Parallel()

	registry, fetcher, reference, _ := publish(t)
	registry.Intercept = func(writer http.ResponseWriter, req *http.Request, _ []byte) bool {
		if req.URL.Query().Has("token") {
			writer.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(writer, `{"errors":[{"code":"DENIED","message":"hunter2"}]}`)
		} else {
			//nolint:gosec // A test registry.
			http.Redirect(writer, req, req.URL.Path+"?token=hunter2", http.StatusTemporaryRedirect)
		}

		return true
	}

	for want, ref := range map[string]string{
		"403 Forbidden":           reference,
		"invalid image reference": "user:hunter2@example.invalid/x:latest",
	} {
		err := get(t, fetcher, ref)
		if err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "hunter2") {
			t.Fatalf("%s: %v", want, err)
		}
	}
}
