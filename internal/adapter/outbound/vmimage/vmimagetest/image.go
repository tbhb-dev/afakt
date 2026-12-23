// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimagetest

import (
	"testing"

	specs "github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// Image publishes a small linux image for arch under an index, and returns the
// descriptors of its manifest and its layer.
func (r *Registry) Image(
	tb testing.TB,
	repository, arch string,
) (ocispec.Descriptor, ocispec.Descriptor) {
	tb.Helper()

	var built ocispec.Image

	built.OS, built.Architecture = "linux", arch

	config := r.Put(ocispec.MediaTypeImageConfig, encode(tb, built))
	layer := r.Put(ocispec.MediaTypeImageLayer, []byte("the layer of "+repository))
	manifest := r.Manifest(tb, config, layer)

	var platform ocispec.Platform

	platform.OS, platform.Architecture = "linux", arch

	entry := manifest
	entry.Platform = &platform

	var index ocispec.Index

	index.Versioned = specs.Versioned{SchemaVersion: schema}
	index.MediaType, index.Manifests = ocispec.MediaTypeImageIndex, []ocispec.Descriptor{entry}
	r.Tag(repository, "latest", r.Put(ocispec.MediaTypeImageIndex, encode(tb, index)))

	return manifest, layer
}
