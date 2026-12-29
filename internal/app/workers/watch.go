// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"log/slog"
	"time"
)

// watchInterval separates two looks at the reservations.
const watchInterval = 5 * time.Second

// Reservations is the database's side of the job that takes reservations back.
type Reservations interface {
	// WithdrawStale takes back each reservation that's due at now, for a server
	// that has watched since watching.
	WithdrawStale(ctx context.Context, now, watching time.Time) error
}

// Watch looks at the reservations at once and then every few seconds, until ctx
// ends or somebody calls the function that it returns, which also waits for the
// last look. Only a server with the lock on its database may call it.
func Watch(ctx context.Context, log *slog.Logger, reservations Reservations) func() {
	if reservations == nil {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		watch(ctx, log, reservations)
	}()

	return func() { cancel(); <-done }
}

func watch(ctx context.Context, log *slog.Logger, reservations Reservations) {
	watching := time.Now()

	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	said := ""

	for ctx.Err() == nil {
		outcome := ""

		err := reservations.WithdrawStale(ctx, time.Now(), watching)
		if err != nil {
			outcome = err.Error()
		}

		// One line for each new failure, and none for the end of the server.
		if outcome != said && ctx.Err() == nil {
			said = outcome

			if err != nil {
				log.WarnContext(ctx, "couldn't look for silent reservations, and tries again",
					"error", err)
			}
		}

		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
