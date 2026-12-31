// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"io"
	"regexp"
)

// SignedImage is an image whose signature somebody has just checked.
type SignedImage struct {
	Digest string      // What the signature covers.
	Parts  []ImageFile // All its files, with the index and the manifest.
}

// ImageFile is one file of an image.
type ImageFile struct {
	Digest string
	Size   int64
}

// ImagePull is how far the server is with the pull of an image.
type ImagePull struct {
	// Done says that the server has the image, with its signature checked.
	Done bool
	// Progress is how many bytes of the image the server has.
	Progress int64
	// Files are the files of the image, once Done.
	Files []ImageFile
}

// InstanceImage is the private image of one instance, as the instance's worker gets it from its
// server. Each error of it is an [ImageError], unless ctx has ended.
type InstanceImage interface {
	// Pull has the server pull the image for the CPU type arch, and returns how far it is. The
	// server answers within a few seconds, so a caller asks until the pull is done.
	Pull(ctx context.Context, arch string) (ImagePull, error)
	// Open opens one file of the image. Its caller checks the content.
	Open(ctx context.Context, digest string) (io.ReadCloser, error)
}

// ImagePart is an open file of an image. Its reader closes it.
type ImagePart struct {
	io.ReadSeekCloser

	MediaType string // Of an index or a manifest, and else empty.
}

// PrivateImage is afakt's image with the agents. Only the server can sign in for it.
const PrivateImage = "ghcr.io/tbhb-dev/afakt-workload-agents"

// imageWithDigest is an image reference that names its content.
var imageWithDigest = regexp.MustCompile(`^[^@\s]+@(sha256:[0-9a-f]{64})$`)

// ImageDigest returns the digest of an image reference, such as
// tools@sha256:..., and false for a reference without one.
func ImageDigest(reference string) (string, bool) {
	parts := imageWithDigest.FindStringSubmatch(reference)
	if parts == nil {
		return "", false
	}

	return parts[1], true
}
