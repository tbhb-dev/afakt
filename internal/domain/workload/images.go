// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import "io"

// ErrNoImageToken means that no checked secret can read afakt's private image.
const ErrNoImageToken Error = "image-token-missing"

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

// The kinds of an ImageError.
const (
	ErrImageNotFound Error = "image-not-found"
	ErrImageRefused  Error = "image-token-refused"
	ErrImageUnsigned Error = "image-not-signed"
	ErrImagePull     Error = "image-pull-failed"
)

// ImageError says why a pull failed. A log can have all of it, so whoever makes one
// uses only the errors above and fixed words.
type ImageError struct {
	Kind   error  // One of the errors above.
	Reason string // In afakt's own words, or "". Never text from a vendor, or an address.
}

func (e *ImageError) Error() string {
	if e.Reason == "" {
		return e.Kind.Error()
	}

	return e.Kind.Error() + ": " + e.Reason
}

func (e *ImageError) Unwrap() error { return e.Kind }
