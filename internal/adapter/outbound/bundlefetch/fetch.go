// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package bundlefetch downloads platform bundles from public OCI registries.
package bundlefetch

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/domain/release"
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
}

// Signature returns the .sigstore.json file of platform's bundle in listed, and
// downloads nothing of the bundle itself.
func (f Fetcher) Signature(
	ctx context.Context, listed release.Release, platform string,
) ([]byte, error) {
	var data []byte

	bundle := listed.Platforms[platform]
	err := f.call(ctx, bundle, func(ctx context.Context, repo *remote.Repository) error {
		var err error

		data, err = signature(ctx, repo, bundle, platform)

		return err
	})

	return data, err
}

func signature(
	ctx context.Context, repo *remote.Repository, bundle release.Platform, platform string,
) ([]byte, error) {
	desc, err := find(ctx, repo, platform, ".sigstore.json")
	if err != nil {
		return nil, err
	}

	if desc.Digest.String() == bundle.Digest {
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
// the size and the digest that it lists. To download nothing large in vain,
// verify the signature of that digest first.
func (f Fetcher) Archive(
	ctx context.Context, listed release.Release, platform, path string,
) error {
	bundle := listed.Platforms[platform]

	return f.call(ctx, bundle, func(ctx context.Context, repo *remote.Repository) error {
		desc, err := find(ctx, repo, platform, "")
		if err != nil {
			return err
		}

		if desc.Digest.String() != bundle.Digest || desc.Size != bundle.Size {
			return mismatch(desc.Size, desc.Digest.String(), bundle.Size, bundle.Digest)
		}

		return save(ctx, repo, desc, path)
	})
}

// call runs try with the repository of bundle, under one limit for all of its requests.
func (f Fetcher) call(
	ctx context.Context,
	bundle release.Platform,
	try func(context.Context, *remote.Repository) error,
) error {
	if bundle.Size <= 0 || bundle.Size == math.MaxInt64 {
		return errRelease
	}

	repo, asked, err := f.repository(bundle.Address)
	if err != nil {
		return err
	}

	// No fault page covers bundles, so an error has no fault.
	return errors.Join(faults.Call(ctx, faults.Options{
		Operation: "bundlefetch.fetch",
		Subject:   repo.Reference.Registry,
		Limit:     downloadLimit,
		Tries:     1,
	}, func(ctx context.Context) error { return asked.name(try(ctx, repo)) }))
}

// hosts notes the host of each request. The last one is where a download failed,
// and after a redirect it isn't the registry's.
type hosts struct {
	next http.RoundTripper
	last atomic.Pointer[string]
}

// RoundTrip notes the host and nothing else: the rest of an address can have a token.
func (h *hosts) RoundTrip(req *http.Request) (*http.Response, error) {
	h.last.Store(&req.URL.Host)

	resp, err := h.next.RoundTrip(req)

	return resp, errors.Join(err)
}

// name puts the host before err, so that a person knows what to allow. A file of
// this computer that fails isn't the host's doing.
func (h *hosts) name(err error) error {
	host := h.last.Load()
	if err == nil || host == nil || errors.As(err, new(*fs.PathError)) {
		return err
	}

	// A redirect's host is text from outside, and a terminal shows it.
	quoted := strconv.QuoteToASCII(strings.TrimSuffix(*host, ":443"))

	return fmt.Errorf("%.260s: %w", quoted[1:len(quoted)-1], err)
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

func (f Fetcher) repository(address string) (*remote.Repository, *hosts, error) {
	repo, err := remote.NewRepository(address)
	if err != nil || repo.Reference.ValidateReferenceAsDigest() != nil {
		return nil, nil, fmt.Errorf("%w: address must name a manifest digest", errRelease)
	}

	var client auth.Client

	client.Client, client.Cache = faults.NewHTTPClient(f.Transport, silenceLimit), auth.NewCache()
	repo.Client, repo.MaxMetadataBytes = &client, documentLimit

	asked := &hosts{next: client.Client.Transport} //nolint:exhaustruct_v5 // Nothing asked yet.
	client.Client.Transport = asked

	return repo, asked, nil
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
