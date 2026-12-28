// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// Pull downloads afakt's private image with a project's packages token.
type Pull struct {
	Cache  Cache
	Images Images
	// Unsupported says why this computer can't run local workloads, which need the image.
	Unsupported error
}

// Route returns the function behind the server's route for pulls into the folder cache, or nil
// if this server has no such route. Each call takes a grant of its own, with an audit entry
// before the download. After the end of ctx, a failure is that end.
func (p Pull) Route(
	service *Service, project, cache string,
) func(ctx context.Context, reference string) (digest string, err error) {
	if p.Unsupported != nil || cache == "" {
		return nil
	}

	return func(ctx context.Context, reference string) (string, error) {
		grant, err := service.GrantImagePull(ctx, project)
		if err != nil {
			return "", err
		}

		digest, err := p.image(ctx, port.NewSecretValue(grant.Value()), cache, reference)
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}

		return digest, errors.Join(err)
	}
}

func (p Pull) image(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	release, err := p.Cache.Use(ctx, cache)
	if err != nil {
		return "", errors.Join(err)
	}
	defer release()

	digest, err := p.Images.Fetch(ctx, token, cache, reference)

	return digest, errors.Join(err)
}
