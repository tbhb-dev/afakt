// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagecache"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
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
	})

	t.Run("fetchContainer reports a managed cache miss", func(t *testing.T) {
		t.Parallel()

		var from source

		from.fetcher.Cache = cache

		var plan boot

		plan.Managed, plan.Cache, plan.Spec.ImageRef = true, cache, missingRef

		_, err := plan.fetchContainer(t.Context(), t.TempDir(), from)
		if !errors.Is(err, vmimage.ErrNotCached) || errors.Is(err, workloads.ErrUnsupported) {
			t.Fatalf("managed fetchContainer with uncached image: %v", err)
		}

		plan.Managed = false

		_, err = plan.fetchContainer(t.Context(), t.TempDir(), from)
		if !errors.Is(err, workloads.ErrUnsupported) {
			t.Fatalf("unmanaged fetchContainer without PullImage: %v", err)
		}
	})
}

// roundTrip answers the requests of a test's registry client.
type roundTrip func(*http.Request) (*http.Response, error)

func (answer roundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	return answer(request)
}

// Without a reference of its own, a workload gets the image that this system
// boots. CI's Windows job picks this test by its name too.
func TestInstanceFilesFromPinnedImage(t *testing.T) {
	t.Parallel()

	want, err := vmimage.Pinned(osdrivers.VMImageName(runtime.GOARCH))
	if err != nil {
		t.Fatal(err)
	}

	var fetcher vmimage.Fetcher

	fetcher.Cache = t.TempDir()
	// The registry has nothing, so the error names what was asked for.
	fetcher.Transport = roundTrip(func(request *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		recorder.WriteHeader(http.StatusNotFound)

		response := recorder.Result()
		response.Request = request

		return response, nil
	})

	synctest.Test(t, func(t *testing.T) {
		err = fetchVM(t.Context(), t.TempDir(), "", "", fetcher)
	})

	if !errors.Is(err, errdef.ErrNotFound) || !strings.Contains(err.Error(), want) {
		t.Fatalf("fetchVM = %v; want the registry's refusal of %s", err, want)
	}
}

// ghcr.io can say for a while that a built-in base image's tag isn't there.
func TestBuiltInTagComesBack(t *testing.T) {
	t.Parallel()

	reg := vmimagetest.New(t)
	reg.Image(t, "tbhb-dev/afakt-base-alpine", runtime.GOARCH)

	synctest.Test(t, func(t *testing.T) {
		var (
			plan  boot
			from  source
			asked int
		)

		from.prefix, from.fetcher.Cache = publicImages, t.TempDir()
		from.fetcher.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			answer := httptest.NewRecorder()

			asked++
			if asked == 1 {
				http.NotFound(answer, req)
			} else {
				reg.ServeHTTP(answer, req)
			}

			response := answer.Result()
			response.Request = req

			return response, nil
		})

		_, err := plan.fetchContainer(t.Context(), t.TempDir(), from)
		if err != nil {
			t.Fatal(err)
		}
	})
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

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	for _, file := range files {
		got, readErr := root.ReadFile(file.Name)
		if readErr != nil || string(got) != file.Data {
			t.Fatalf("%s: got %q err=%v, want %q", file.Name, got, readErr, file.Data)
		}
	}

	recorded, err := root.ReadFile(vmImageFile)
	if err != nil || string(recorded) != archive {
		t.Fatalf("vm-image record = %q err=%v, want %q", recorded, err, archive)
	}

	_, err = root.Stat(imagecache.UsesFile)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache-uses should not be written for a local archive, stat err=%v", err)
	}
}

func TestFetchVMMissingLocalFile(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing-vm.tar")

	var fetcher vmimage.Fetcher

	err := fetchVM(t.Context(), t.TempDir(), "", missing, fetcher)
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

			var fetcher vmimage.Fetcher

			err = fetchVM(t.Context(), t.TempDir(), "", bad, fetcher)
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

	err := preparePrivateImage(t, provider, cachedRef)
	if err == nil || !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("Prepare with missing local VM image: %v", err)
	}
}

// preparePrivateImage prepares the image of reference from the cache alone.
func preparePrivateImage(t *testing.T, provider Provider, reference string) error {
	t.Helper()

	var prep workloads.Preparation

	prep.Image = workloads.PrivateImage
	prep.ImageDigest = strings.TrimPrefix(reference, workloads.PrivateImage+"@")

	return provider.Prepare(t.Context(), prep, nil, func(int64) {})
}

// pullingImage is an image that the server is still pulling, and then refuses.
type pullingImage struct {
	polls *atomic.Int32
}

func (i pullingImage) Pull(context.Context, string) (workloads.ImagePull, error) {
	if i.polls.Add(1) < 3 {
		return workloads.ImagePull{Done: false, Progress: 1000, Files: nil}, nil
	}

	return workloads.ImagePull{}, &workloads.ImageError{Kind: workloads.ErrImageRefused, Reason: ""}
}

func (pullingImage) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.ErrUnsupported
}

// Liveness: while the server pulls, its bytes count as the preparation's progress, so that
// the server doesn't take the reservation back.
func TestManagedPrepareReportsServerProgress(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	provider.Assets, provider.Cache = t.TempDir(), t.TempDir()
	provider.VMImage = writeLocalVMArchive(t, vmimagetest.VMFiles(runtime.GOARCH))

	var (
		needs workloads.Preparation
		most  atomic.Int64
	)

	needs.Image = workloads.PrivateImage
	needs.ImageDigest = "sha256:" + strings.Repeat("0", 64)

	err := provider.Prepare(t.Context(), needs, pullingImage{new(atomic.Int32)},
		func(done int64) { most.Store(max(most.Load(), done)) })
	if !errors.Is(err, workloads.ErrImageRefused) ||
		PreparationReason(err) != "image-token-refused" {
		t.Errorf("prepare: %v", err)
	}

	if most.Load() < 1000 {
		t.Errorf("progress %d", most.Load())
	}
}
