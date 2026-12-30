// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	modelfaults "go.tbhb.dev/afakt/internal/modules/models/faults"
)

// Logged returns dial, which logs why it can't reach the server. The guest can
// cause any number of dials, so the same reason again isn't logged. A dial that
// fails after ctx has ended says nothing about the server.
func Logged(log *slog.Logger, dial Dial) Dial {
	var (
		mutex sync.Mutex
		last  string // Why the last dial failed, or empty if it didn't.
	)

	return func(ctx context.Context) (net.Conn, error) {
		conn, err := dial(ctx)
		if err != nil && ctx.Err() != nil {
			return nil, err
		}

		mutex.Lock()
		defer mutex.Unlock()

		reason := ""
		if err != nil {
			reason = err.Error()
		}

		if reason != "" && reason != last {
			log.WarnContext(ctx, "model requests don't reach the server", "reason", err)
		}

		last = reason

		return conn, err
	}
}

// Timeout returns what tells reporter that the server didn't answer a request.
func Timeout(reporter faults.Reporter) func(context.Context) {
	return func(ctx context.Context) {
		reporter.Report(ctx, faults.Report{
			Fault:     modelfaults.ServerHangs(),
			Subject:   "afakt server",
			State:     faults.Unresolved,
			Since:     time.Now(),
			Tries:     1,
			Source:    "llmlink.send",
			LastError: "no answer to the model request",
		})
	}
}
