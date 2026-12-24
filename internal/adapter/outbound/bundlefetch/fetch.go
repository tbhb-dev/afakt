// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package bundlefetch downloads platform bundles from public OCI registries.
package bundlefetch

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	documentLimit = 1 << 20
	silenceLimit  = 30 * time.Second
	downloadLimit = 6 * time.Hour // A slow download that still moves may go on.
	fileMode      = 0o600
)

var errRelease = errors.New("invalid release bundle")

// Fetcher downloads anonymously. Transport overrides the default HTTP transport.
type Fetcher struct {
	Transport http.RoundTripper
	//exhaustruct:optional
	Silence time.Duration // How long no byte may arrive. Zero means 30 seconds.
}

// Signature returns the .sigstore.json file of platform's bundle in release, and
// downloads nothing of the bundle itself.
func (f Fetcher) Signature(
	ctx context.Context, release releaselist.Release, platform string,
) ([]byte, error) {
	var data []byte

	listed := release.Platforms[platform]
	err := f.call(ctx, listed, func(ctx context.Context, repo *remote.Repository) error {
		var err error

		data, err = signature(ctx, repo, listed, platform)

		return err
	})

	return data, err
}

func signature(
	ctx context.Context, repo *remote.Repository, listed releaselist.Platform, platform string,
) ([]byte, error) {
	desc, err := find(ctx, repo, platform, ".sigstore.json")
	if err != nil {
		return nil, err
	}

	if desc.Digest.String() == listed.Digest {
		return nil, fmt.Errorf("%w: the signature has the digest of the archive", errRelease)
	}

	if desc.Size <= 0 || desc.Size > documentLimit {
		return nil, errRelease
	}

	data, err := content.FetchAll(ctx, repo.Blobs(), desc)
	if err != nil {
		return nil, errors.Join(registryhttp.Classify(ctx, err))
	}

	return data, nil
}

// Archive writes platform's bundle to the new file path, and checks that it has
// the size and the digest that release lists. To download nothing large in vain,
// verify the signature of that digest first.
func (f Fetcher) Archive(
	ctx context.Context, release releaselist.Release, platform, path string,
) error {
	listed := release.Platforms[platform]

	return f.call(ctx, listed, func(ctx context.Context, repo *remote.Repository) error {
		desc, err := find(ctx, repo, platform, "")
		if err != nil {
			return err
		}

		if desc.Digest.String() != listed.Digest || desc.Size != listed.Size {
			return mismatch(desc.Size, desc.Digest.String(), listed.Size, listed.Digest)
		}

		return save(ctx, repo, desc, path)
	})
}

// call runs try with the repository of listed, under one limit for all of its requests.
func (f Fetcher) call(
	ctx context.Context,
	listed releaselist.Platform,
	try func(context.Context, *remote.Repository) error,
) error {
	if listed.Size <= 0 || listed.Size == math.MaxInt64 {
		return errRelease
	}

	repo, err := f.repository(listed.Address)
	if err != nil {
		return err
	}

	// No fault page covers bundles, so an error has no fault.
	return errors.Join(faults.Call(ctx, faults.Options{
		Operation: "bundlefetch.fetch",
		Subject:   repo.Reference.Registry,
		Limit:     downloadLimit,
		Tries:     1,
	}, func(ctx context.Context) error { return try(ctx, repo) }))
}

// find returns the layer of platform's bundle, or of the file with suffix beside it.
func find(
	ctx context.Context, repo *remote.Repository, platform, suffix string,
) (ocispec.Descriptor, error) {
	manifest, err := documents(ctx, repo)
	if err != nil {
		return ocispec.Descriptor{}, err
	}

	name := "afakt-" + platform + ".tar.gz" + suffix

	found, ok := layer(manifest, name)
	if !ok {
		return found, fmt.Errorf("%w: missing %s", errRelease, name)
	}

	return found, nil
}

func documents(ctx context.Context, repo *remote.Repository) (ocispec.Manifest, error) {
	var manifest ocispec.Manifest

	desc, err := repo.Resolve(ctx, repo.Reference.Reference)
	if err != nil {
		return manifest, errors.Join(registryhttp.Classify(ctx, err))
	}

	if desc.Size < 0 || desc.Size > documentLimit {
		return manifest, errRelease
	}

	data, err := content.FetchAll(ctx, repo.Manifests(), desc)
	if err != nil {
		return manifest, errors.Join(registryhttp.Classify(ctx, err))
	}

	if json.Unmarshal(data, &manifest) != nil {
		return manifest, errRelease
	}

	return manifest, nil
}

func (f Fetcher) repository(address string) (*remote.Repository, error) {
	repo, err := remote.NewRepository(address)
	if err != nil || repo.Reference.ValidateReferenceAsDigest() != nil {
		return nil, fmt.Errorf("%w: address must name a manifest digest", errRelease)
	}

	var client auth.Client

	client.Client = faults.NewHTTPClient(f.Transport, cmp.Or(f.Silence, silenceLimit))
	client.Cache = auth.NewCache()
	repo.Client, repo.MaxMetadataBytes = &client, documentLimit

	return repo, nil
}

// layer finds the named file in the digest-addressed manifest.
func layer(manifest ocispec.Manifest, name string) (ocispec.Descriptor, bool) {
	for _, desc := range manifest.Layers {
		if desc.Annotations[ocispec.AnnotationTitle] == name {
			return desc, true
		}
	}

	return ocispec.Descriptor{}, false //nolint:exhaustruct_v5 // No match.
}

func save(
	ctx context.Context,
	repo *remote.Repository,
	desc ocispec.Descriptor,
	path string,
) error {
	_, body, err := repo.Blobs().FetchReference(ctx, desc.Digest.String())
	if err != nil {
		return errors.Join(registryhttp.Classify(ctx, err))
	}
	defer func() { _ = body.Close() }()

	path = filepath.Clean(path)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
	if err != nil {
		return errors.Join(err)
	}

	hash := sha256.New()
	size, readErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, desc.Size+1))
	actual := fmt.Sprintf("sha256:%x", hash.Sum(nil))

	if readErr != nil {
		err = registryhttp.Classify(ctx, readErr)
	} else if size != desc.Size || actual != desc.Digest.String() {
		err = mismatch(size, actual, desc.Size, desc.Digest.String())
	}

	err = errors.Join(err, file.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}

	return nil
}

func mismatch(size int64, sum string, wantSize int64, wantSum string) error {
	got := fmt.Sprintf("%d bytes, %s", size, sum)
	want := fmt.Sprintf("%d bytes, %s", wantSize, wantSum)

	return fmt.Errorf("%w: got %s; want %s", errRelease, got, want)
}
