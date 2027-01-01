// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
)

// noRegistry fails a test that sends any request.
type noRegistry struct{ t *testing.T }

func (n noRegistry) RoundTrip(request *http.Request) (*http.Response, error) {
	n.t.Errorf("request to %s", request.URL)

	return nil, errors.ErrUnsupported
}

// files are the parts of an image in memory. A digest in endless has no end.
type files struct {
	content map[string][]byte
	endless string
	read    *int
}

func (f files) Size(digest string) (int64, bool) {
	content, known := f.content[digest]

	return int64(len(content)), known
}

func (f files) Open(_ context.Context, digest string) (io.ReadCloser, error) {
	if digest == f.endless {
		return io.NopCloser(endlessReader{f.read}), nil
	}

	return io.NopCloser(bytes.NewReader(f.content[digest])), nil
}

type endlessReader struct{ read *int }

func (r endlessReader) Read(data []byte) (int, error) {
	*r.read += len(data)
	if *r.read > 1<<20 {
		return 0, io.ErrUnexpectedEOF // Without a limit, this is where the test ends.
	}

	return len(data), nil
}

// put adds content to the image, and describes it.
func (f files) put(mediaType string, content []byte) ocispec.Descriptor {
	sum := sha256.Sum256(content)

	var desc ocispec.Descriptor

	desc.MediaType, desc.Size = mediaType, int64(len(content))
	desc.Digest = digest.Digest("sha256:" + hex.EncodeToString(sum[:]))
	f.content[desc.Digest.String()] = content

	return desc
}

// smallImage returns the parts of an image, with the digests of its manifest and layer.
func smallImage(t *testing.T) (files, string, string) {
	t.Helper()

	image := files{content: map[string][]byte{}, endless: "", read: new(int)}

	var built ocispec.Image

	built.OS, built.Architecture = "linux", runtime.GOARCH

	config, err := json.Marshal(built)
	if err != nil {
		t.Fatal(err)
	}

	var manifest ocispec.Manifest

	manifest.SchemaVersion, manifest.MediaType = 2, ocispec.MediaTypeImageManifest
	manifest.Config = image.put(ocispec.MediaTypeImageConfig, config)
	layer := image.put(ocispec.MediaTypeImageLayer, []byte("a layer"))
	manifest.Layers = []ocispec.Descriptor{layer}

	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}

	return image, image.put(
		ocispec.MediaTypeImageManifest,
		data,
	).Digest.String(), layer.Digest.String()
}

func fetchParts(t *testing.T, parts files, cache, digest string) error {
	t.Helper()

	var fetcher vmimage.Fetcher

	fetcher.Cache, fetcher.Parts, fetcher.Transport = cache, parts, noRegistry{t}

	_, err := fetcher.Image(t.Context(), workloads.PrivateImage+"@"+digest, runtime.GOARCH,
		t.TempDir())

	return err
}

func stored(cache, digest string) bool {
	_, err := os.Stat(filepath.Join(cache, "blobs", digest[len("sha256:"):]))

	return err == nil
}

// Safety: with Parts, no request goes to a registry. The manifest has to match the digest of
// the reference, and the size that it gives a file is the most that's read of it.
func TestParts(t *testing.T) {
	t.Parallel()

	image, manifest, layer := smallImage(t)
	cache := t.TempDir()

	err := fetchParts(t, image, cache, manifest)
	if err != nil || !stored(cache, manifest) || !stored(cache, layer) {
		t.Fatalf("an image from its parts: %v", err)
	}

	// Another manifest under the digest that the reference names.
	other, otherCache := files{
		content: map[string][]byte{},
		endless: "",
		read:    new(int),
	}, t.TempDir()
	other.content[manifest] = []byte(`{"mediaType":"` + ocispec.MediaTypeImageManifest + `"}`)

	err = fetchParts(t, other, otherCache, manifest)
	if !errors.Is(err, vmimage.ErrMismatch) || stored(otherCache, manifest) {
		t.Errorf("another manifest: %v", err)
	}

	endless, endlessCache := image, t.TempDir()
	endless.endless = layer

	err = fetchParts(t, endless, endlessCache, manifest)
	if !errors.Is(err, vmimage.ErrMismatch) || stored(endlessCache, layer) {
		t.Errorf("an endless layer: %v", err)
	}

	// The limit is one byte over the size, and io.Copy asks for no more than it may get.
	if *image.read > len("a layer")+1 {
		t.Errorf("%d bytes read of the endless layer", *image.read)
	}

	err = fetchParts(t, image, t.TempDir(), "sha256:"+hex.EncodeToString(make([]byte, 32)))
	if err == nil {
		t.Error("a manifest that isn't listed")
	}
}
