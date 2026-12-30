// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"io"
)

// SignedImage is an image whose signature somebody has just checked.
type SignedImage struct {
	Digest string   // What the signature covers.
	Parts  []string // The digests of all its files, with the index and the manifest.
}

// ImagePart is an open file of an image. Its reader closes it.
type ImagePart struct {
	io.ReadSeekCloser

	MediaType string // Of an index or a manifest, and else empty.
}

// PrivateImage is afakt's image with the agents. Only the server can sign in for it.
const PrivateImage = "ghcr.io/tbhb-dev/afakt-workload-agents"
