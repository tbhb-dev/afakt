// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package localworkload

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/domain/port"
)

// ServerPuller returns the private-image puller that this host's server uses.
func ServerPuller() port.ImagePuller { return PullImage }

// PullImage is a [port.ImagePuller].
func PullImage(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	var fetcher vmimage.Fetcher

	return pull(ctx, private(fetcher), token, cache, reference)
}

// private checks the signature of each image that it gets with fetcher.
func private(fetcher vmimage.Fetcher) vmimage.Private {
	return vmimage.Private{
		Fetcher: fetcher, Verify: releasebundle.VerifyImage,
		Signature: releasebundle.ErrSignature, Root: releasebundle.ErrTrustedRoot,
	}
}

func pull(
	ctx context.Context, images vmimage.Private, token port.SecretValue, cache, reference string,
) (string, error) {
	var digest string

	release, err := imagecache.Cache{}.Use(ctx, cache)
	if err == nil {
		defer release()

		digest, err = images.Fetch(ctx, token, cache, reference)
	}

	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}

	return digest, errors.Join(err)
}
