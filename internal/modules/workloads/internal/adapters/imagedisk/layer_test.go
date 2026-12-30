// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk/imagedisktest"
)

const gzipped, zstded = "gzip", "zstd"

// blob packs a layer as kind says, and returns its file, its descriptor and its diff ID.
func blob(
	t *testing.T, kind string, entries []imagedisktest.Entry,
) (string, ocispec.Descriptor, string) {
	t.Helper()

	plain := imagedisktest.Pack(t, entries)

	var (
		packed bytes.Buffer
		desc   ocispec.Descriptor
		writer io.WriteCloser
		err    error
	)

	switch kind {
	case gzipped:
		writer = gzip.NewWriter(&packed)
	case zstded:
		writer, err = zstd.NewWriter(&packed)
	default:
		packed.Write(plain)
	}

	if writer != nil {
		_, writeErr := writer.Write(plain)
		err = errors.Join(err, writeErr, writer.Close())
	}

	name := filepath.Join(t.TempDir(), "blob")

	err = errors.Join(err, os.WriteFile(name, packed.Bytes(), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	desc.MediaType, desc.Size = "layer.tar+"+kind, int64(packed.Len())
	if kind == "" {
		desc.MediaType = ocispec.MediaTypeImageLayer
	}

	desc.Digest = digest.FromBytes(packed.Bytes())

	return name, desc, digest.FromBytes(plain).String()
}

// disk writes the layers, and returns what's on the disk.
func disk(t *testing.T, layers ...imagedisk.Layer) ([]byte, error) {
	t.Helper()

	out, err := os.CreateTemp(t.TempDir(), "*.erofs")
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(imagedisk.Write(out, t.TempDir(), layers...), out.Close())
	data, readErr := os.ReadFile(out.Name())

	return data, errors.Join(err, readErr)
}

func TestBlobReadsEachCompression(t *testing.T) {
	t.Parallel()

	layers, merged := imagedisktest.Fixture()
	want, err := os.ReadFile(imagedisktest.Write(t, merged))

	for _, kind := range []string{"", gzipped, zstded} {
		opened := make([]imagedisk.Layer, 0, len(layers))

		for _, entries := range layers {
			name, desc, diffID := blob(t, kind, entries)
			opened = append(opened, imagedisk.Blob(t.Context(), name, desc, diffID))
		}

		got, diskErr := disk(t, opened...)
		if errors.Join(err, diskErr) != nil || !bytes.Equal(got, want) {
			t.Errorf("%q: %v %v", kind, err, diskErr)
		}
	}
}

func TestBlobRefusesALyingLayer(t *testing.T) {
	t.Parallel()

	// Each change makes the word about the layer wrong.
	other := digest.FromString("x")

	type claim = ocispec.Descriptor

	entries := []imagedisktest.Entry{imagedisktest.File("name", "data")}

	for name, lie := range map[string]func(desc *claim, diffID *string){
		"smaller than the file": func(desc *claim, _ *string) { desc.Size-- },
		"larger than the file":  func(desc *claim, _ *string) { desc.Size++ },
		"another digest":        func(desc *claim, _ *string) { desc.Digest = other },
		"another diff ID":       func(_ *claim, diffID *string) { *diffID = other.String() },
		"an unknown type":       func(desc *claim, _ *string) { desc.MediaType = "layer.tar+xz" },
	} {
		for _, kind := range []string{"", gzipped, zstded} {
			path, desc, diffID := blob(t, kind, entries)
			lie(&desc, &diffID)

			_, err := disk(t, imagedisk.Blob(t.Context(), path, desc, diffID))
			if err == nil || !strings.Contains(err.Error(), "can't be applied") {
				t.Errorf("%s %q: %v", name, kind, err)
			}
		}
	}
}
