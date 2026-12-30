// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise private fetchContainer and fetchVM helpers.

import (
	"archive/tar"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagecache"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

// seedPrivateCache downloads a test image into cache from a local registry, then
// closes the registry so any later fetch must come from the cache alone.
func seedPrivateCache(t *testing.T, cache string) string {
	t.Helper()

	registry := vmimagetest.New(t)
	_, repo, _ := strings.Cut(workloads.PrivateImage, "/")
	manifest, _ := registry.Image(t, repo, runtime.GOARCH)

	var fetcher vmimage.Fetcher

	fetcher.Cache = cache
	fetcher.Transport = registry.Transport()

	ref := registry.Host() + "/" + repo + "@" + manifest.Digest.String()

	_, err := fetcher.Image(t.Context(), ref, runtime.GOARCH, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	registry.Close()

	return workloads.PrivateImage + "@" + manifest.Digest.String()
}

func writeLocalVMArchive(t *testing.T, files []vmimagetest.File) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "next-"+runtime.GOARCH+".tar")

	err := os.WriteFile(path, vmimagetest.Tar(t, files), privateFile)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestManagedPrivateImageReadsCache(t *testing.T) {
	t.Parallel()

	cache := t.TempDir()
	cachedRef := seedPrivateCache(t, cache)
	missingRef := workloads.PrivateImage +
		"@sha256:0000000000000000000000000000000000000000000000000000000000000000"

	t.Run("fetchContainer uses cache when managed", func(t *testing.T) {
		t.Parallel()
		checkManagedFetch(t, cache, cachedRef, missingRef)
	})

	t.Run("Prepare sets Managed on plan", func(t *testing.T) {
		t.Parallel()
		checkPrepareUncached(t, cache, missingRef)
	})

	t.Run("Prepare reads cached private image without ErrNotCached", func(t *testing.T) {
		t.Parallel()
		checkPrepareCached(t, cache, cachedRef)
	})
}

func checkManagedFetch(t *testing.T, cache, cachedRef, missingRef string) {
	t.Helper()

	var from source

	from.fetcher.Cache = cache

	var plan boot

	plan.Managed = true
	plan.Cache = cache
	plan.Spec.ImageRef = cachedRef

	got, err := plan.fetchContainer(t.Context(), t.TempDir(), from)
	if err != nil {
		t.Fatalf("managed fetchContainer with cached private image: %v", err)
	}

	if got != cachedRef {
		t.Fatalf("got %q, want %q", got, cachedRef)
	}

	// Managed with missing cache entry reports ErrNotCached, not ErrUnsupported.
	plan.Spec.ImageRef = missingRef

	_, err = plan.fetchContainer(t.Context(), t.TempDir(), from)
	if !errors.Is(err, vmimage.ErrNotCached) || errors.Is(err, workloads.ErrUnsupported) {
		t.Fatalf("managed fetchContainer with uncached image: %v", err)
	}

	// Unmanaged without PullImage still refuses with ErrUnsupported.
	plan.Managed = false

	_, err = plan.fetchContainer(t.Context(), t.TempDir(), from)
	if !errors.Is(err, workloads.ErrUnsupported) {
		t.Fatalf("unmanaged fetchContainer without PullImage: %v", err)
	}
}

func checkPrepareUncached(t *testing.T, cache, missingRef string) {
	t.Helper()

	provider := managedProvider(t)
	provider.Assets = t.TempDir()
	provider.Cache = cache
	provider.VMImage = writeLocalVMArchive(t, vmimagetest.VMFiles(runtime.GOARCH))

	err := provider.Prepare(t.Context(), privatePreparation(missingRef), func(int64) {})
	if !errors.Is(err, vmimage.ErrNotCached) || errors.Is(err, workloads.ErrUnsupported) ||
		PreparationReason(err) == domain.ImageInvalid {
		t.Fatalf("managed Prepare with uncached private image: err=%v reason=%s",
			err, PreparationReason(err))
	}
}

func checkPrepareCached(t *testing.T, cache, cachedRef string) {
	t.Helper()

	provider := managedProvider(t)
	provider.Assets = t.TempDir()
	provider.Cache = cache
	provider.VMImage = writeLocalVMArchive(t, vmimagetest.VMFiles(runtime.GOARCH))

	err := provider.Prepare(t.Context(), privatePreparation(cachedRef), func(int64) {})
	// The synthetic test layer is not a real container tar/ext4 so imageDisk may
	// fail later, but fetchContainer must not fail with ErrNotCached or ErrUnsupported.
	if errors.Is(err, vmimage.ErrNotCached) || errors.Is(err, workloads.ErrUnsupported) ||
		PreparationReason(err) == domain.ImageInvalid {
		t.Fatalf("managed Prepare with cached private image: err=%v reason=%s",
			err, PreparationReason(err))
	}
}

func TestFetchVMLocalFile(t *testing.T) {
	t.Parallel()

	files := vmimagetest.VMFiles(runtime.GOARCH)
	archive := writeLocalVMArchive(t, files)
	dir := t.TempDir()

	var fetcher vmimage.Fetcher // Nil transport: must never touch a registry.

	err := fetchVM(t.Context(), dir, "", archive, fetcher)
	if err != nil {
		t.Fatalf("fetchVM local archive: %v", err)
	}

	kept, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = kept.Close() }()

	for _, file := range files {
		got, readErr := kept.ReadFile(file.Name)
		if readErr != nil || string(got) != file.Data {
			t.Fatalf("%s: got %q err=%v, want %q", file.Name, got, readErr, file.Data)
		}
	}

	recorded, err := kept.ReadFile(vmImageFile)
	if err != nil || string(recorded) != archive {
		t.Fatalf("vm-image record = %q err=%v, want %q", recorded, err, archive)
	}

	_, err = os.Stat(filepath.Join(dir, imagecache.UsesFile))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache-uses should not be written for a local archive, stat err=%v", err)
	}
}

func TestFetchVMMissingLocalFile(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing-vm.tar")

	err := fetchVM(t.Context(), t.TempDir(), "", missing, noFetcher())
	if err == nil || !errors.Is(err, os.ErrNotExist) ||
		!strings.Contains(err.Error(), missing) {
		t.Fatalf("missing local archive: %v", err)
	}
}

func TestFetchVMInvalidLocalFile(t *testing.T) {
	t.Parallel()

	otherArch := "arm64"
	if runtime.GOARCH == "arm64" {
		otherArch = "amd64"
	}

	good := vmimagetest.Tar(t, vmimagetest.VMFiles(runtime.GOARCH))
	damaged := bytes.Replace(good, []byte("kernel image"), []byte("kernel imagE"), 1)

	for name, test := range map[string]struct {
		content []byte
		want    error
	}{
		"not a tar":          {bytes.Repeat([]byte("x"), 1024), tar.ErrHeader},
		"wrong architecture": {vmimagetest.Tar(t, vmimagetest.VMFiles(otherArch)), os.ErrInvalid},
		"bad checksum":       {damaged, os.ErrInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bad := filepath.Join(t.TempDir(), "bad.tar")

			err := os.WriteFile(bad, test.content, privateFile)
			if err != nil {
				t.Fatal(err)
			}

			err = fetchVM(t.Context(), t.TempDir(), "", bad, noFetcher())
			if err == nil || !errors.Is(err, test.want) || !strings.Contains(err.Error(), bad) {
				t.Fatalf("%s: got %v, want %v naming %q", name, err, test.want, bad)
			}
		})
	}
}

func TestProviderPrepareLocalVMErrorNamesFile(t *testing.T) {
	t.Parallel()

	cache := t.TempDir()
	cachedRef := seedPrivateCache(t, cache)
	missing := filepath.Join(t.TempDir(), "absent-vm.tar")

	provider := managedProvider(t)
	provider.Assets = t.TempDir()
	provider.Cache = cache
	provider.VMImage = missing

	if got := provider.imageSource().vmFile; got != missing {
		t.Fatalf("imageSource().vmFile = %q, want %q", got, missing)
	}

	err := provider.Prepare(t.Context(), privatePreparation(cachedRef), func(int64) {})
	if err == nil || !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("Prepare with missing local VM image: %v", err)
	}
}

// privatePreparation is a preparation of the private image at ref.
func privatePreparation(ref string) workloads.Preparation {
	var preparation workloads.Preparation

	preparation.Image = workloads.PrivateImage
	preparation.ImageDigest = strings.TrimPrefix(ref, workloads.PrivateImage+"@")

	return preparation
}

// noFetcher has no transport, so it never touches a registry.
func noFetcher() vmimage.Fetcher {
	var fetcher vmimage.Fetcher

	return fetcher
}
