// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"net/http"
	"time"
)

// A server that stops right after a probe misses the next two, and the second one ends
// 3 seconds after the stop. One miss can also come from a computer that slept, or from
// a server that somebody restarts.
const (
	probeEvery = time.Second
	probeLimit = time.Second // At most probeEvery, so that probes never overlap.
	maxMissed  = 2
)

// Watch returns a context that ends with the code server-stopped within 3 seconds after
// the server stopped answering. The end of ctx keeps its own cause.
//
// It's for the time in which a command waits for a person or a tool. Cancel it before a
// request that saves something: only the answer to that request says what happened.
func (c *Client) Watch(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)

	go func() {
		ticker := time.NewTicker(probeEvery)
		defer ticker.Stop()

		for missed := 0; missed < maxMissed; {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}

			var health any

			ask := call{http.MethodGet, "/healthz", nil, probeLimit, maxStatus, false}

			err := c.do(ctx, ask, &health)
			if err == nil {
				missed = 0
			} else {
				missed++
			}
		}

		cancel(stopped("", ""))
	}()

	return ctx, func() { cancel(nil) }
}
