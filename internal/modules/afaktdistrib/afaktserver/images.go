// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of distribution: the check
// of who published an image.
package afaktserver

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasebundle"
)

var (
	// ErrSignature means that no signature of an image is the publishing workflow's.
	ErrSignature = releasebundle.ErrSignature
	// ErrTrustedRoot means that nothing could be checked, so it says nothing about the image.
	ErrTrustedRoot = releasebundle.ErrTrustedRoot
)

// VerifyImage checks that one of bundles, each the content of a Sigstore bundle, is the
// publishing workflow's signature of the image with digest. It keeps its files in trustDir.
func VerifyImage(ctx context.Context, digest string, bundles [][]byte, trustDir string) error {
	return releasebundle.VerifyImage(ctx, digest, bundles, trustDir)
}
