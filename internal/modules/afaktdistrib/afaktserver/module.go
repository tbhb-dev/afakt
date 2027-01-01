// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of distribution: the check
// of who published an image.
package afaktserver

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasebundle"
)

var _ afaktdistrib.ImageSignatures = (*Module)(nil)

// Module is the module of distribution in the server.
type Module struct{}

// New returns the module.
func New() *Module { return new(Module) }

// VerifyImage is [afaktdistrib.ImageSignatures.VerifyImage].
func (*Module) VerifyImage(
	ctx context.Context, digest string, bundles [][]byte, trustDir string,
) error {
	return releasebundle.VerifyImage(ctx, digest, bundles, trustDir)
}
