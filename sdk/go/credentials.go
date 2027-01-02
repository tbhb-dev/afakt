// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sdk

import (
	"context"
	"time"
)

func expired(at time.Time) bool {
	return !at.IsZero() && !time.Now().Before(at)
}

func (c *Client) requestContext(parent context.Context) (context.Context, context.CancelCauseFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	if c.expires.IsZero() {
		return ctx, cancel
	}

	timer := time.AfterFunc(time.Until(c.expires), func() { cancel(ErrCredentialsExpired) })

	return ctx, func(cause error) {
		timer.Stop()
		cancel(cause)
	}
}
