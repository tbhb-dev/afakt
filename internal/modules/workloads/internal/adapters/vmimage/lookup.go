// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"oras.land/oras-go/v2/content"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// Processors asks the registry for which CPU types the private image with digest has a linux
// build. It reads the index, or the manifest and its configuration, and no layer. It writes
// nothing into the cache, and checks no signature, because nothing of the image gets used.
// Its errors have only fixed words. Without an answer from the registry before the end of ctx,
// the error is [workloads.ErrImageUnreachable].
func (p Private) Processors(
	ctx context.Context, token Token, cache, digest string,
) ([]string, error) {
	fetcher := p.Fetcher
	fetcher.Cache = cache
	fetcher.Credential.Username, fetcher.Credential.Password = imageAccount, string(token.Reveal())
	// A fetcher signs in only with a check of signatures, for the downloads that it makes.
	fetcher.Verify = func(ctx context.Context, digest string, bundles [][]byte) error {
		return p.Verify(ctx, digest, bundles, signatureDir(cache))
	}

	puller, err := fetcher.open(workloads.PrivateImage + "@" + digest)
	if err != nil {
		return nil, p.failure(err)
	}

	var found []string

	limits := puller.limits("vmimage.lookup", resolveLimit,
		workloadfaults.ImageRegistryUnreachable())

	err = retry.Retry(ctx, limits, func(ctx context.Context) error {
		var err error

		found, err = puller.processors(ctx)

		return err
	})
	if err == nil {
		return found, nil
	}

	failed := p.failure(err)
	if errors.Is(failed, workloads.ErrImagePull) && unanswered(err) {
		failed.Kind, failed.Reason = workloads.ErrImageUnreachable, ""
	}

	return nil, failed
}

// unanswered says whether err means that the registry gave no whole answer in time.
func unanswered(err error) bool {
	fault, named := faults.Of(err)

	return named && (fault == workloadfaults.ImageRegistryUnreachable() ||
		fault == workloadfaults.ImageDownloadSlow()) ||
		errors.Is(err, context.DeadlineExceeded)
}

// processors asks the registry once for the CPU types of the image.
func (p *pull) processors(ctx context.Context) ([]string, error) {
	desc, data, err := p.rootDocument(ctx)
	if err != nil {
		return nil, err
	}

	switch desc.MediaType {
	case ocispec.MediaTypeImageIndex, dockerList:
		var index ocispec.Index

		err = parse(desc, data, &index)

		return linuxProcessors(index), err
	case ocispec.MediaTypeImageManifest, dockerManifest:
		return p.configured(ctx, desc, data)
	default:
		return nil, fmt.Errorf("%s is no image manifest: %w", desc.Digest, os.ErrInvalid)
	}
}

// rootDocument reads the index or the manifest that the reference names, and checks it
// against the reference's digest.
func (p *pull) rootDocument(ctx context.Context) (ocispec.Descriptor, []byte, error) {
	desc, body, err := p.repo.Manifests().FetchReference(ctx, p.repo.Reference.Reference)
	if err != nil {
		return desc, nil, p.lookupFailure(ctx, err)
	}
	defer func() { _ = body.Close() }()

	err = check(desc, manifestLimit)
	if err == nil && desc.Digest.String() != p.repo.Reference.Reference {
		err = ErrMismatch
	}

	if err != nil {
		return desc, nil, err
	}

	data, err := content.ReadAll(body, desc)
	if err != nil {
		return desc, nil, p.lookupFailure(ctx, err)
	}

	return desc, data, nil
}

// configured returns the CPU type of the image with the manifest data, which only its
// configuration says. It returns none for an image that isn't for linux.
func (p *pull) configured(
	ctx context.Context, desc ocispec.Descriptor, data []byte,
) ([]string, error) {
	var manifest ocispec.Manifest

	err := parse(desc, data, &manifest)
	if err == nil {
		err = check(manifest.Config, manifestLimit)
	}

	if err != nil {
		return nil, err
	}

	data, err = content.FetchAll(ctx, p.repo.Blobs(), manifest.Config)
	// Only the requested digest can be unknown for good. A manifest names the configuration,
	// and ghcr.io can briefly say "not found" about what it has, so another try can pass.
	if absent(err) {
		err = os.ErrNotExist
	}

	if err != nil {
		return nil, p.lookupFailure(ctx, err)
	}

	var built ocispec.Image

	err = parse(manifest.Config, data, &built)
	if err != nil || built.OS != linux {
		return nil, err
	}

	return []string{built.Architecture}, nil
}

// lookupFailure says in fixed words why a request of the lookup failed.
func (p *pull) lookupFailure(ctx context.Context, err error) error {
	return p.unanswered(ctx, err, fmt.Errorf("look up the image: %w", classify(ctx, err)))
}

// Cached returns the CPU types for which the folder cache has the whole image with digest. It
// reads no layer, because a file gets its digest as its name only once its content matches.
func (p Private) Cached(ctx context.Context, cache, digest string) []string {
	var fetcher Fetcher

	fetcher.Cache = cache

	puller, err := fetcher.open(workloads.PrivateImage + "@" + digest)
	if err != nil {
		return nil
	}

	desc, err := puller.cachedDescriptor(ctx, digest)
	if err != nil {
		return nil
	}

	entries := []ocispec.Descriptor{desc}

	if desc.MediaType == ocispec.MediaTypeImageIndex || desc.MediaType == dockerList {
		var index ocispec.Index

		if decode(Cache{Dir: cache}.entry(digest), desc, &index) != nil {
			return nil
		}

		entries = index.Manifests
	}

	var found []string

	for _, entry := range entries {
		processor, whole := puller.whole(ctx, entry.Digest.String())
		if whole {
			found = append(found, processor)
		}
	}

	return found
}

// whole returns the CPU type of the linux image with the manifest digest, if the cache has
// all of its files.
func (p *pull) whole(ctx context.Context, digest string) (string, bool) {
	cache := Cache{Dir: p.Cache}

	desc, err := p.cachedDescriptor(ctx, digest)
	if err != nil {
		return "", false
	}

	var manifest ocispec.Manifest

	if decode(cache.entry(digest), desc, &manifest) != nil ||
		!cache.has(append(slices.Clone(manifest.Layers), manifest.Config)) {
		return "", false
	}

	var built ocispec.Image

	config := manifest.Config
	if check(config, manifestLimit) != nil ||
		decode(cache.entry(config.Digest.String()), config, &built) != nil || built.OS != linux {
		return "", false
	}

	return built.Architecture, true
}

// has says whether the cache has a file for each of parts, with its size.
func (c Cache) has(parts []ocispec.Descriptor) bool {
	for _, part := range parts {
		if check(part, layerLimit) != nil {
			return false
		}

		info, err := os.Stat(c.entry(part.Digest.String()))
		if err != nil || !info.Mode().IsRegular() || info.Size() != part.Size {
			return false
		}
	}

	return true
}

// linuxProcessors returns the CPU types of the linux images that index lists.
func linuxProcessors(index ocispec.Index) []string {
	var found []string

	for _, entry := range index.Manifests {
		if entry.Platform != nil && entry.Platform.OS == linux {
			found = append(found, entry.Platform.Architecture)
		}
	}

	slices.Sort(found)

	return slices.Compact(found)
}

// parse decodes the content of desc.
func parse(desc ocispec.Descriptor, data []byte, into any) error {
	// The decoder's error can repeat the registry's words.
	if json.Unmarshal(data, into) != nil {
		return fmt.Errorf("%s isn't valid JSON: %w", desc.Digest, os.ErrInvalid)
	}

	return nil
}
