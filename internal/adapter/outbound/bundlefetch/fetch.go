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
	"strings"
	"time"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

const (
	documentLimit = 1 << 20
	silenceLimit  = 30 * time.Second
	fileMode      = 0o600
)

var errRelease = errors.New("invalid release bundle")

// Fetcher downloads anonymously. Transport overrides the default HTTP transport.
type Fetcher struct {
	Transport http.RoundTripper
}

// Fetch writes afakt-<platform>.tar.gz and its .sigstore.json into dir.
// The caller creates dir, which must have no files with those names. Both files are checked
// against their descriptors; the caller still needs to verify the signature.
func (f Fetcher) Fetch(
	ctx context.Context,
	release releaselist.Release,
	platform, dir string,
) error {
	listed := release.Platforms[platform]
	if !validRequest(listed.Size, platform, dir) {
		return errRelease
	}

	repo, err := f.repository(listed.Address)
	if err != nil {
		return err
	}

	manifest, err := documents(ctx, repo)
	if err != nil {
		return err
	}

	name := "afakt-" + platform + ".tar.gz"
	sigName := name + ".sigstore.json"

	archive, found := layer(manifest, name)
	if !found {
		return fmt.Errorf("%w: missing %s", errRelease, name)
	}

	signature, found := layer(manifest, sigName)
	if !found {
		return fmt.Errorf("%w: missing %s", errRelease, sigName)
	}

	if archive.Digest.String() != listed.Digest || archive.Size != listed.Size {
		return mismatch(archive.Size, archive.Digest.String(), listed.Size, listed.Digest)
	}

	if signature.Size <= 0 || signature.Size > documentLimit {
		return errRelease
	}

	return place(ctx, repo, archive, signature, filepath.Join(dir, name))
}

func validRequest(size int64, platform, dir string) bool {
	return size > 0 && size < math.MaxInt64 && platform != "" &&
		!strings.ContainsAny(platform, "/\\") && dir != ""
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

func place(
	ctx context.Context,
	repo *remote.Repository,
	archive, signature ocispec.Descriptor,
	dest string,
) error {
	err := save(ctx, repo, archive, dest)
	if err != nil {
		return err
	}

	err = save(ctx, repo, signature, dest+".sigstore.json")
	if err != nil {
		return errors.Join(err, os.Remove(dest))
	}

	return nil
}

func (f Fetcher) repository(address string) (*remote.Repository, error) {
	repo, err := remote.NewRepository(address)
	if err != nil || repo.Reference.ValidateReferenceAsDigest() != nil {
		return nil, fmt.Errorf("%w: address must name a manifest digest", errRelease)
	}

	var web http.Client

	base := cmp.Or(f.Transport, http.DefaultTransport)
	web.Transport = &registryhttp.Transport{Base: base, Limit: silenceLimit}

	var client auth.Client

	client.Client, client.Cache = &web, auth.NewCache()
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

	file, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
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
