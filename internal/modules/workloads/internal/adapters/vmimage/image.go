// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/opencontainers/go-digest"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

const (
	layerLimit = 2 << 30
	imageLimit = 4 << 30 // All the layers of one image.
	layerCount = 128

	dockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
	dockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	linux          = "linux"

	// What cosign calls a signature, its manifest and its one layer alike.
	bundleType     = "application/vnd.dev.sigstore.bundle.v0.3+json"
	bundleLimit    = 1 << 20
	signatureCount = 16
)

var (
	// ErrTooManySignatures means that nobody checked an image, because it has more
	// signatures than afakt reads.
	ErrTooManySignatures = fmt.Errorf("the image has more than %d signatures", signatureCount)
	// ErrSignatureGone means that the image is there, and a signature listed for it
	// isn't.
	ErrSignatureGone = errors.New("the registry lists a signature of the image and doesn't have it")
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

	desc, err := p.find(ctx, blobs)
	if err != nil {
		return "", err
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

// find returns what the reference names, after the check of who signed it. With Parts, it
// first puts that file into the folder blobs.
func (p *pull) find(ctx context.Context, blobs string) (ocispec.Descriptor, error) {
	if p.Parts != nil {
		err := p.root(ctx, blobs)
		if err != nil {
			return ocispec.Descriptor{}, err
		}
	}

	desc, err := p.describe(ctx)
	if err != nil {
		return desc, err
	}

	return desc, p.checkSigner(ctx, desc)
}

// describe returns what the reference names, from the cache or else from the registry.
func (p *pull) describe(ctx context.Context) (ocispec.Descriptor, error) {
	desc, err := p.cachedDescriptor(ctx, p.repo.Reference.Reference)
	if err != nil && !p.CacheOnly && p.Parts == nil {
		return p.resolve(ctx)
	}

	return desc, err
}

// root puts the manifest or index that the reference names into the cache, from Parts.
// Only its digest counts, so no other content can take its place.
func (p *pull) root(ctx context.Context, blobs string) error {
	ref := p.repo.Reference.Reference
	size, known := p.Parts.Size(ref)

	var desc ocispec.Descriptor

	desc.Digest, desc.Size = digest.Digest(ref), size

	err := check(desc, manifestLimit)
	if err == nil && !known {
		err = fmt.Errorf("the server didn't list %s: %w", ref, os.ErrNotExist)
	}

	if err != nil {
		return err
	}

	return p.place(ctx, desc, true, filepath.Join(blobs, desc.Digest.Encoded()))
}

// checkSigner hands the signatures of image to Verify. It asks the registry for
// them each time, because the cache knows only that content is whole.
func (p *pull) checkSigner(ctx context.Context, image ocispec.Descriptor) error {
	if p.Verify == nil {
		return nil
	}

	if p.CacheOnly {
		return ErrNotCached
	}

	var bundles [][]byte

	limits := p.limits(
		"vmimage.signatures",
		resolveLimit,
		workloadfaults.ImageRegistryUnreachable(),
	)

	err := retry.Retry(ctx, limits, func(ctx context.Context) error {
		var err error

		bundles, err = p.bundles(ctx, image)

		return err
	})
	if err != nil {
		return errors.Join(err)
	}

	return p.Verify(ctx, image.Digest.String(), bundles)
}

// bundles asks the registry once for the signatures of image.
func (p *pull) bundles(ctx context.Context, image ocispec.Descriptor) ([][]byte, error) {
	failed := func(what string, err error) error {
		return p.unanswered(ctx, err, fmt.Errorf("%s: %w", what, classify(ctx, err)))
	}

	var listed []ocispec.Descriptor

	err := p.repo.Referrers(ctx, image, bundleType, func(page []ocispec.Descriptor) error {
		listed = append(listed, page...)
		if len(listed) > signatureCount {
			return ErrTooManySignatures
		}

		return nil
	})
	if errors.Is(err, ErrTooManySignatures) {
		return nil, ErrTooManySignatures
	}

	if err != nil {
		return nil, failed("list the signatures", err)
	}

	var bundles [][]byte

	for _, desc := range listed {
		bundle, found, err := p.bundle(ctx, desc, image.Digest)
		if ctx.Err() == nil && errors.Is(err, errdef.ErrNotFound) {
			return nil, ErrSignatureGone
		}

		if err != nil {
			return nil, failed("read a signature", err)
		}

		if found {
			bundles = append(bundles, bundle)
		}
	}

	return bundles, nil
}

// bundle reads the Sigstore bundle of one listed signature. It finds none in a
// manifest that's malformed or too large.
func (p *pull) bundle(
	ctx context.Context, desc ocispec.Descriptor, image digest.Digest,
) ([]byte, bool, error) {
	small := check(desc, manifestLimit) == nil
	if !small || desc.MediaType != ocispec.MediaTypeImageManifest {
		return nil, false, nil
	}

	data, err := content.FetchAll(ctx, p.repo.Manifests(), desc)
	if err != nil {
		return nil, false, errors.Join(err)
	}

	layer, found := bundleLayer(data, image)
	if !found {
		return nil, false, nil
	}

	data, err = content.FetchAll(ctx, p.repo.Blobs(), layer)

	return data, err == nil, errors.Join(err)
}

// bundleLayer returns the one layer of a signature's manifest, if it's a
// signature of image.
func bundleLayer(data []byte, image digest.Digest) (ocispec.Descriptor, bool) {
	var (
		manifest ocispec.Manifest
		none     ocispec.Descriptor
	)

	if json.Unmarshal(data, &manifest) != nil || manifest.ArtifactType != bundleType ||
		manifest.Subject == nil || manifest.Subject.Digest != image || len(manifest.Layers) != 1 {
		return none, false
	}

	layer := manifest.Layers[0]

	return layer, layer.MediaType == bundleType && check(layer, bundleLimit) == nil
}

// cachedDescriptor returns the verified descriptor of a cached manifest or
// index when ref names a sha256 digest, so a cached digest pull needs no network.
// Without one, it says why, as notCached does.
func (p *pull) cachedDescriptor(ctx context.Context, ref string) (ocispec.Descriptor, error) {
	var desc, none ocispec.Descriptor

	if !validDigest.MatchString(ref) {
		return none, ErrNotCached
	}

	entry := Cache{Dir: p.Cache}.entry(ref)

	info, err := os.Stat(entry)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > manifestLimit) {
		err = ErrMismatch
	}

	if err == nil {
		err = verify(ctx, entry, Blob{Digest: ref, Size: info.Size()})
	}

	if err != nil {
		return none, notCached(ctx, entry, err)
	}

	desc.Digest, desc.Size = digest.Digest(ref), info.Size()
	desc.MediaType = cachedMediaType(entry, desc)

	if desc.MediaType == "" {
		return none, ErrNotCached
	}

	return desc, nil
}

func cachedMediaType(entry string, desc ocispec.Descriptor) string {
	var doc struct {
		MediaType string               `json:"mediaType"`
		Manifests []ocispec.Descriptor `json:"manifests"`
		Layers    []ocispec.Descriptor `json:"layers"`
	}

	if decode(entry, desc, &doc) != nil {
		return ""
	}

	switch {
	case doc.MediaType != "":
		return doc.MediaType
	case len(doc.Manifests) > 0:
		return ocispec.MediaTypeImageIndex
	case len(doc.Layers) > 0:
		return ocispec.MediaTypeImageManifest
	}

	return ""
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

	p.begin(total)

	return append([]ocispec.Descriptor{manifest.Config}, manifest.Layers...), nil
}
