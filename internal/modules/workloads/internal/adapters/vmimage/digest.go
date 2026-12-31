// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"errors"
	"fmt"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// Digest asks the registry which manifest or index reference names now, and
// pulls nothing. It doesn't use the cache, because an old answer isn't what the
// tag names now. It fails with [workloads.ErrImageNotFound] or
// [workloads.ErrImageRefused] if the registry says so.
func (f Fetcher) Digest(ctx context.Context, reference string) (string, error) {
	repo, err := f.repository(reference)
	if err != nil {
		return "", err
	}

	var asking pull

	asking.Fetcher, asking.name, asking.repo = f, reference, repo

	var desc ocispec.Descriptor

	limits := asking.limits("vmimage.digest", resolveLimit,
		workloadfaults.ImageRegistryUnreachable())

	err = retry.Retry(ctx, limits, func(ctx context.Context) error {
		var err error

		desc, err = repo.Resolve(ctx, repo.Reference.Reference)
		if err != nil {
			return asking.unanswered(ctx, err, classify(ctx, err))
		}

		return nil
	})

	switch {
	case errors.Is(err, errdef.ErrNotFound):
		return "", fmt.Errorf("%w: %w", workloads.ErrImageNotFound, err)
	case errors.Is(err, registryhttp.ErrRefused):
		return "", fmt.Errorf("%w: %w", workloads.ErrImageRefused, err)
	case err != nil:
		return "", fmt.Errorf("resolve the tag: %w", err)
	}

	err = check(desc, manifestLimit)
	if err != nil {
		return "", err
	}

	return desc.Digest.String(), nil
}
