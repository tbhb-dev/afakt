// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"net/http"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

const workersPath = "/api/v1/workers"

// Workers returns the workers that nobody has removed, by name.
func (c *Client) Workers(ctx context.Context) ([]serverv1.Worker, error) {
	var list serverv1.WorkerList

	ask := call{http.MethodGet, workersPath, nil, shortLimit, maxList, false}
	err := c.do(ctx, ask, &list)

	return list.Workers, err
}
