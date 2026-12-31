// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"oras.land/oras-go/v2/errdef"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// Digest returns the digest that the image a caller wrote stands for now, and
// pulls nothing. A reference with a sha256 digest needs no registry. For a tag,
// it asks the registry which index or manifest the tag names, and not the cache,
// because an old answer isn't what the tag names now. It fails with
// [workloads.ErrImageReference], [workloads.ErrImageNotFound] or
// [workloads.ErrImageRefused].
func (f Fetcher) Digest(ctx context.Context, written string) (string, error) {
	location, err := Location(written)
	if err != nil {
		return "", err
	}

	if _, digest, pinned := strings.Cut(location, "@"); pinned {
		if !validDigest.MatchString(digest) {
			return "", fmt.Errorf("%w: only a sha256 digest works", workloads.ErrImageReference)
		}

		return digest, nil
	}

	repo, err := f.repository(location)
	if err != nil {
		return "", err
	}

	var asking pull

	asking.Fetcher, asking.name, asking.repo = f, location, repo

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
