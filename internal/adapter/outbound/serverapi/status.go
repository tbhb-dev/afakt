// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/ownership"
)

const (
	statusPath  = "/api/v1/server"
	statusLimit = 4 * time.Second
	maxStatus   = 4 << 10
)

// ServerStatus asks the server on the client's socket. An answer means that it's
// ready.
func (c *Client) ServerStatus(ctx context.Context) (ownership.ServerStatus, error) {
	var status serverv1.ServerStatus

	ask := call{http.MethodGet, statusPath, nil, statusLimit, maxStatus, false}
	err := c.do(ctx, ask, &status)

	return ownership.ServerStatus{
		Version: status.Version, PID: status.Pid, Requests: status.Requests,
	}, err
}
