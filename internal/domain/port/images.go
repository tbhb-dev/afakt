// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"errors"
)

// ImagePuller downloads afakt's private image into the folder cache, after it has
// checked who signed it. reference is a tag or a digest. It returns the signed digest
// that the reference stands for. Its only errors are *ImageError and the end of ctx.
type ImagePuller func(
	ctx context.Context, token SecretValue, cache, reference string,
) (digest string, err error)

// The kinds of an ImageError.
var (
	ErrImageNotFound = errors.New("image-not-found")
	ErrImageRefused  = errors.New("image-token-refused")
	ErrImageUnsigned = errors.New("image-not-signed")
	ErrImagePull     = errors.New("image-pull-failed")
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
