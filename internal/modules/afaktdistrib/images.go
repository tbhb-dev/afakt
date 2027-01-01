// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktdistrib

import (
	"context"
	"errors"
)

var (
	// ErrSignature means that no signature of an image is the publishing workflow's.
	ErrSignature = errors.New("the image has no valid signature of its publisher")
	// ErrTrustedRoot means that nothing could be checked, so it says nothing
	// about a signature.
	ErrTrustedRoot = errors.New("get Sigstore's trusted root")
)

// ImageSignatures checks who signed afakt's private image.
type ImageSignatures interface {
	// VerifyImage checks that one of bundles, each the content of a Sigstore bundle, is the
	// publishing workflow's signature of the image with digest. It keeps its files in
	// trustDir. The error is ErrSignature or ErrTrustedRoot, and never both.
	VerifyImage(ctx context.Context, digest string, bundles [][]byte, trustDir string) error
}
