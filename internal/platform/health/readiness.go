// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Readiness says whether a program is ready for work, for a route other than /readyz. It
// returns an error when ctx ends before the checks answer.
type Readiness func(ctx context.Context) (bool, error)

// cache has what asks the checks of readiness of one Checklist.
type cache struct {
	once sync.Once
	ask  ask
}

// Readiness answers from the same cached result as /readyz: the program is ready while
// every check of readiness passes and service hasn't ended. Anyone can call it often,
// because an answer counts for a second. Like [Handler], it takes the checks that are
// there, and fails if two have one name.
func (c *Checklist) Readiness(service context.Context) (Readiness, error) {
	err := errors.Join(c.twice...)
	if err != nil {
		return nil, err
	}

	asked := c.askReady(service)

	return func(ctx context.Context) (bool, error) {
		states, answered := asked(ctx)
		if !answered {
			return false, fmt.Errorf("health checks: %w", ctx.Err())
		}

		return service.Err() == nil && passed(states), nil
	}, nil
}

// askReady returns what asks the checks of readiness. [Handler] and [Checklist.Readiness]
// share it, so /readyz and the other routes get one answer from one run. The first call of
// either one takes the checks that are there, and its runs end with its service. So give
// both the context of the program.
func (c *Checklist) askReady(service context.Context) ask {
	c.shared.once.Do(func() { c.shared.ask = reused(service, c.ready) })

	return c.shared.ask
}
