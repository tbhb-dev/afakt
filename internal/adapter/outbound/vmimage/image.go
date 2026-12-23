// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	layerLimit = 2 << 30
	imageLimit = 4 << 30 // All the layers of one image.
	layerCount = 128

	dockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
	dockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	linux          = "linux"
)

// Image fetches the linux image for arch that reference names, and puts its
// blobs under layout/blobs/sha256, with an index that lists it. It returns the digest of the image's
// manifest.
func (f Fetcher) Image(ctx context.Context, reference, arch, layout string) (string, error) {
	puller, err := f.open(reference)
	// Don't name a reference that didn't parse: it may hold a password.
	if err != nil {
		return "", err
	}

	defer puller.finish()

	digest, err := puller.image(ctx, arch, layout)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", reference, err)
	}

	return digest, nil
}

func (p *pull) image(ctx context.Context, arch, layout string) (string, error) {
	blobs := filepath.Join(layout, "blobs", "sha256")

	err := os.MkdirAll(blobs, privateDir)
	if err != nil {
		return "", errors.Join(err)
	}

	desc, ok := p.cachedDescriptor(ctx, p.repo.Reference.Reference)
	if !ok {
		desc, err = p.resolve(ctx)
		if err != nil {
			return "", err
		}
	}

	if desc.MediaType == ocispec.MediaTypeImageIndex || desc.MediaType == dockerList {
		desc, err = p.platform(ctx, desc, arch, blobs)
		if err != nil {
			return "", err
		}
	}

	if desc.MediaType != ocispec.MediaTypeImageManifest && desc.MediaType != dockerManifest {
		return "", fmt.Errorf("%s is no image manifest: %w", desc.Digest, os.ErrInvalid)
	}

	err = p.copy(ctx, desc, arch, blobs)
	if err != nil {
		return "", err
	}

	return desc.Digest.String(), writeIndex(layout, desc)
}

// cachedDescriptor returns the verified descriptor of a cached manifest or
// index when ref names a sha256 digest, so a cached digest pull needs no network.
func (p *pull) cachedDescriptor(ctx context.Context, ref string) (ocispec.Descriptor, bool) {
	var desc ocispec.Descriptor

	if !validDigest.MatchString(ref) {
		return desc, false
	}

	entry := Cache{Dir: p.Cache}.entry(ref)

	info, err := os.Stat(entry)
	if err != nil || !info.Mode().IsRegular() || info.Size() > manifestLimit {
		return desc, false
	}

	if verify(ctx, entry, Blob{Digest: ref, Size: info.Size()}) != nil {
		return desc, false
	}

	desc.Digest, desc.Size = digest.Digest(ref), info.Size()

	mediaType, ok := cachedMediaType(entry, desc)
	if !ok {
		return ocispec.Descriptor{}, false //nolint:exhaustruct_v5 // Zero means uncached.
	}

	desc.MediaType = mediaType

	return desc, true
}

func cachedMediaType(entry string, desc ocispec.Descriptor) (string, bool) {
	var doc struct {
		MediaType string               `json:"mediaType"`
		Manifests []ocispec.Descriptor `json:"manifests"`
		Layers    []ocispec.Descriptor `json:"layers"`
	}

	if decode(entry, desc, &doc) != nil {
		return "", false
	}

	switch {
	case doc.MediaType != "":
		return doc.MediaType, true
	case len(doc.Manifests) > 0:
		return ocispec.MediaTypeImageIndex, true
	case len(doc.Layers) > 0:
		return ocispec.MediaTypeImageManifest, true
	default:
		return "", false
	}
}

// writeIndex makes the folder at layout an OCI layout that holds one image.
func writeIndex(layout string, image ocispec.Descriptor) error {
	var index ocispec.Index

	index.SchemaVersion, index.MediaType = 2, ocispec.MediaTypeImageIndex
	index.Manifests = []ocispec.Descriptor{image}

	data, err := json.Marshal(index)
	if err != nil {
		return errors.Join(err)
	}

	//nolint:mnd // Private.
	return errors.Join(os.WriteFile(filepath.Join(layout, ocispec.ImageIndexFile), data, 0o600))
}

// copy places the manifest, configuration and layers of an image, and checks
// that it's built for arch.
func (p *pull) copy(ctx context.Context, desc ocispec.Descriptor, arch, blobs string) error {
	var manifest ocispec.Manifest

	err := p.document(ctx, desc, filepath.Join(blobs, desc.Digest.Encoded()), &manifest)
	if err != nil {
		return err
	}

	parts, err := p.measure(manifest)
	if err != nil {
		return err
	}

	for _, part := range parts {
		err = p.place(ctx, part, false, filepath.Join(blobs, part.Digest.Encoded()))
		if err != nil {
			return err
		}
	}

	var built ocispec.Image

	err = decode(filepath.Join(blobs, manifest.Config.Digest.Encoded()), manifest.Config, &built)
	if err != nil {
		return err
	}

	if built.OS != linux || built.Architecture != arch {
		return fmt.Errorf("%s isn't built for %s/%s: %w", desc.Digest, linux, arch, os.ErrInvalid)
	}

	return nil
}

// platform picks the manifest for linux and arch from an index.
func (p *pull) platform(
	ctx context.Context, desc ocispec.Descriptor, arch, blobs string,
) (ocispec.Descriptor, error) {
	var index ocispec.Index

	err := p.document(ctx, desc, filepath.Join(blobs, desc.Digest.Encoded()), &index)
	if err != nil {
		return desc, err
	}

	for _, entry := range index.Manifests {
		if entry.Platform != nil && entry.Platform.OS == linux &&
			entry.Platform.Architecture == arch {
			return entry, check(entry, manifestLimit)
		}
	}

	return desc, fmt.Errorf(
		"%s has no image for %s/%s: %w",
		desc.Digest,
		linux,
		arch,
		os.ErrNotExist,
	)
}

// measure checks the parts of an image against the limits before any arrives.
func (p *pull) measure(manifest ocispec.Manifest) ([]ocispec.Descriptor, error) {
	if len(manifest.Layers) > layerCount {
		return nil, fmt.Errorf("the image has more than %d layers: %w", layerCount, os.ErrInvalid)
	}

	err := check(manifest.Config, manifestLimit)
	if err != nil {
		return nil, err
	}

	total := manifest.Config.Size

	for _, layer := range manifest.Layers {
		err = check(layer, layerLimit)
		if err != nil {
			return nil, err
		}

		total += layer.Size
	}

	if total > imageLimit {
		return nil, fmt.Errorf(
			"the image has more than %d bytes: %w",
			int64(imageLimit),
			os.ErrInvalid,
		)
	}

	// The manifest's bytes, counted so far, aren't part of the total.
	p.total, p.done = total, 0

	return append([]ocispec.Descriptor{manifest.Config}, manifest.Layers...), nil
}
