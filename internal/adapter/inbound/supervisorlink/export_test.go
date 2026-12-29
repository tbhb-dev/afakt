// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"log/slog"
	"net"
	"time"
)

// ServeWithin is Serve with other read and write timeouts, and any connection.
func ServeWithin(
	ctx context.Context, listener net.Listener, gateway Gateway, timeout time.Duration,
) error {
	var opts Options

	return serve(ctx, slog.New(slog.DiscardHandler), listener, gateway, opts, timeout)
}
