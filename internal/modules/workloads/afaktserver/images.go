// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

// What the worker API calls for afakt's private image.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib"
	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagecache"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/secretgrants"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// imageHold is how long a request waits for a running pull. It's well below the time that
// the worker gives its request.
const imageHold = 2 * time.Second

// signedImages is what pulls afakt's private image into the server's cache.
func signedImages(server Deps, log *slog.Logger) *app.SignedImages {
	var fetcher vmimage.Fetcher

	fetcher.Transport, fetcher.Reporter = server.Registry, faults.LogReporter{Log: log}

	pull := app.Pull{
		Cache: imagecache.Cache{},
		Images: privateImages{vmimage.Private{
			Fetcher: fetcher, Verify: server.Signatures.VerifyImage,
			Signature: afaktdistrib.ErrSignature, Root: afaktdistrib.ErrTrustedRoot,
		}},
		// The server only downloads, so every system can.
		Unsupported: nil,
	}

	return pull.Signed(secretgrants.New(server.Secrets), log, server.Project, server.CacheDir)
}

// privateImages downloads with the token that secrets grants.
type privateImages struct{ vmimage.Private }

// Fetch is [vmimage.Private.Fetch].
func (p privateImages) Fetch(
	ctx context.Context, token app.ImageToken, cache, reference, arch string,
	watch func(done func() int64),
) (workloads.SignedImage, error) {
	image, err := p.Private.Fetch(ctx, token, cache, reference, arch, watch)

	return image, errors.Join(err)
}

// Processors is [vmimage.Private.Processors].
func (p privateImages) Processors(
	ctx context.Context, token app.ImageToken, cache, digest string,
) ([]string, error) {
	processors, err := p.Private.Processors(ctx, token, cache, digest)

	return processors, errors.Join(err)
}

// Image has the server pull the private image of an instance that the claim's worker holds
// with its reservation, for the CPU type arch, and returns how far the pull is. It waits for
// the pull for at most a few seconds. Every other sender, and every instance without the
// private image, gets [workloads.ErrClaimRefused].
func (m *Module) Image(
	ctx context.Context, claim workloads.Claim, arch string,
) (workloads.ImagePull, error) {
	digest, err := m.privateDigest(ctx, claim)
	if err != nil {
		return workloads.ImagePull{}, err
	}

	return m.images.Poll(ctx, digest, arch, imageHold)
}

// ImageFile opens a file of the private image of an instance that the claim's worker holds. A
// file that the image of that instance doesn't name, or that no pull has listed, is as unknown
// as an instance that the sender doesn't hold.
func (m *Module) ImageFile(
	ctx context.Context, claim workloads.Claim, part string,
) (io.ReadSeekCloser, error) {
	digest, err := m.privateDigest(ctx, claim)
	if err != nil {
		return nil, err
	}

	return m.images.Open(digest, part)
}

// privateDigest returns the digest of the image of the instance that the claim holds, if it's
// the private image.
func (m *Module) privateDigest(ctx context.Context, claim workloads.Claim) (string, error) {
	needs, err := m.claims.Preparation(ctx, claim)
	if err != nil {
		return "", err
	}

	if _, private := domain.PrivateReference(needs.Image); !private {
		return "", workloads.ErrClaimRefused
	}

	return needs.ImageDigest, nil
}
