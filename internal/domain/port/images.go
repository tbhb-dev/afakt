// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import "errors"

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
