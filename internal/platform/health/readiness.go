// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health

import (
	"context"
	"errors"
	"fmt"
)

// Readiness says whether a program is ready for work, for a route other than /readyz. It
// returns an error when ctx ends before the checks answer.
type Readiness func(ctx context.Context) (bool, error)

// Readiness answers as /readyz does: the program is ready while every check of readiness
// passes and service hasn't ended. Anyone can call it often, because an answer counts for a
// second. Like [Handler], it takes the checks that are there, and fails if two have one name.
func (c *Checklist) Readiness(service context.Context) (Readiness, error) {
	err := errors.Join(c.twice...)
	if err != nil {
		return nil, err
	}

	asked := reused(service, c.ready)

	return func(ctx context.Context) (bool, error) {
		states, answered := asked(ctx)
		if !answered {
			return false, fmt.Errorf("health checks: %w", ctx.Err())
		}

		return service.Err() == nil && passed(states), nil
	}, nil
}
