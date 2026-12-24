// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

const (
	vmArch       = "arm64"
	vmRepository = "test/vm"
)

// publishVM starts a registry that holds a VM archive of files.
func publishVM(t *testing.T, files []vmimagetest.File) (
	*vmimagetest.Registry, vmimage.Fetcher, ocispec.Descriptor, ocispec.Descriptor,
) {
	t.Helper()

	registry := vmimagetest.New(t)
	manifest, layer := registry.Archive(t, vmRepository, vmimagetest.Tar(t, files))

	var fetcher vmimage.Fetcher

	fetcher.Cache, fetcher.Transport = t.TempDir(), registry.Transport()

	return registry, fetcher, manifest, layer
}

func vmReference(registry *vmimagetest.Registry) string {
	return registry.Host() + "/" + vmRepository + ":latest"
}

// Only the named files leave the archive, and a second fetch downloads nothing.
func TestArchive(t *testing.T) {
	t.Parallel()

	good := vmimagetest.VMFiles(vmArch)
	registry, fetcher, manifest, _ := publishVM(t, append(slices.Clone(good),
		vmimagetest.File{Name: "../escape", Data: "x"}, vmimagetest.File{Name: "extra", Data: "x"}))

	var progress bytes.Buffer

	for attempt := range 2 {
		progress.Reset()

		fetcher.Progress = new(vmimage.Progress)
		fetcher.Progress.Out = &progress

		dir := t.TempDir()

		digest, _, err := fetcher.Archive(t.Context(), vmReference(registry), vmArch, dir)
		if digest != manifest.Digest.String() {
			t.Fatal(digest, err)
		}

		for _, file := range good {
			//nolint:gosec // Inside the test directory.
			data, err := os.ReadFile(filepath.Join(dir, file.Name))
			if err != nil || string(data) != file.Data {
				t.Fatalf("%s: %q, %v", file.Name, data, err)
			}
		}

		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != len(good) {
			t.Fatalf("unexpected entries: %v, %v", entries, err)
		}

		fetcher.Progress.Finish()

		shown := strings.Contains(progress.String(), "Fetching images")
		if shown != (attempt == 0) {
			t.Fatalf("fetch %d: progress %q", attempt, progress.String())
		}
	}

	// The manifest and the layer, once each.
	if len(registry.Downloads()) != 2 {
		t.Fatalf("downloads: %v", registry.Downloads())
	}
}

// An old afakt boots its cached image after the registry has lost it.
func TestArchiveFromCache(t *testing.T) {
	t.Parallel()

	registry, fetcher, manifest, _ := publishVM(t, vmimagetest.VMFiles(vmArch))
	digest := manifest.Digest.String()
	pinned := registry.Host() + "/" + vmRepository + "@" + digest
	entry := filepath.Join(fetcher.Cache, "blobs", manifest.Digest.Encoded())

	fetch := func() error {
		got, _, err := fetcher.Archive(t.Context(), pinned, vmArch, t.TempDir())
		if err == nil && got != digest {
			t.Fatalf("fetched %s, not %s", got, digest)
		}

		return errors.Join(err)
	}

	err := errors.Join(fetch(), os.Chmod(entry, 0o600), os.WriteFile(entry, []byte("{}"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	// The registry replaces a damaged manifest, and isn't needed for a good one.
	err = fetch()

	registry.Close()

	err = errors.Join(err, fetch())
	if err != nil {
		t.Fatal(err)
	}

	err = os.Remove(entry)
	if err != nil || fetch() == nil {
		t.Fatalf("an image came from nowhere: %v", err)
	}
}

func replaced(files []vmimagetest.File, name, data string) []vmimagetest.File {
	out := slices.Clone(files)
	for i := range out {
		if out[i].Name == name {
			out[i].Data = data
		}
	}

	return out
}

func TestRejectedArchives(t *testing.T) {
	t.Parallel()

	good := vmimagetest.VMFiles(vmArch)
	cases := map[string]struct {
		files []vmimagetest.File
		want  string
	}{
		"checksum":     {replaced(good, "kernel", "bad"), "checksums"},
		"architecture": {vmimagetest.VMFiles("amd64"), "architecture"},
		"incomplete": {
			replaced(good, "SHA256SUMS", vmimagetest.Sums(good[:1])), "checksums",
		},
		"missing": {good[1:], "architecture is missing"},
		"twice":   {append(slices.Clone(good), good[1]), "isn't one plain file"},
		"too large": {
			replaced(good, "architecture", strings.Repeat("a", 5000)), "within its limit",
		},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			registry, fetcher, manifest, layer := publishVM(t, test.files)

			_, _, err := fetcher.Archive(t.Context(), vmReference(registry), vmArch, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), test.want) ||
				!strings.Contains(err.Error(), manifest.Digest.String()) {
				t.Fatalf("accepted: %v", err)
			}

			_, err = os.Stat(filepath.Join(fetcher.Cache, "blobs", layer.Digest.Encoded()))
			if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("bad archive stayed cached: %v", err)
			}
		})
	}
}

func TestRejectedArchiveLayers(t *testing.T) {
	t.Parallel()

	registry, fetcher, _, layer := publishVM(t, vmimagetest.VMFiles(vmArch))
	config := registry.Put(ocispec.MediaTypeEmptyJSON, []byte("{}"))
	other := registry.Put("application/x-tar", []byte("tar"))
	huge := layer
	huge.Size = 1 << 40

	for want, layers := range map[string][]ocispec.Descriptor{
		"invalid VM archive layer": {other},
		"and the limit is":         {huge},
	} {
		registry.Tag(vmRepository, "latest", registry.Manifest(t, config, layers...))

		_, _, err := fetcher.Archive(t.Context(), vmReference(registry), vmArch, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", want, err)
		}
	}
}

// Unpack takes an archive that's already on disk, and verifies it as a fetch does.
func TestUnpack(t *testing.T) {
	t.Parallel()

	good := vmimagetest.VMFiles(vmArch)
	whole := vmimagetest.Tar(t, good)
	damaged := bytes.Replace(whole, []byte("kernel image"), []byte("kernel imagE"), 1)

	cases := map[string]struct {
		archive []byte
		arch    string
		want    string
	}{
		"whole":              {whole, vmArch, ""},
		"wrong architecture": {whole, "amd64", "the architecture isn't amd64"},
		"damaged contents":   {damaged, vmArch, "the checksums don't match"},
		// Past two headers and the first file, so it ends inside the second one.
		"truncated": {whole[:1540], vmArch, "unexpected EOF"},
		"not a tar": {bytes.Repeat([]byte("x"), 1024), vmArch, "read the archive"},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			archive, dir := filepath.Join(t.TempDir(), "vm.tar"), t.TempDir()

			err := os.WriteFile(archive, test.archive, 0o600)
			if err != nil {
				t.Fatal(err)
			}

			err = vmimage.Unpack(archive, test.arch, dir)

			switch {
			case test.want == "":
				data, readErr := os.ReadFile(filepath.Join(dir, "kernel")) //nolint:gosec // Ours.
				if err != nil || string(data) != "kernel image" {
					t.Fatalf("kernel: %q, %v, %v", data, err, readErr)
				}
			case err == nil || !strings.Contains(err.Error(), test.want):
				t.Fatalf("Unpack = %v, want %q", err, test.want)
			}
		})
	}

	err := vmimage.Unpack(filepath.Join(t.TempDir(), "absent"), vmArch, t.TempDir())
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an absent archive: %v", err)
	}
}
