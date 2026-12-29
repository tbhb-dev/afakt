// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
)

var errLook = errors.New("the database is away")

// looks records each look of the job.
type looks struct {
	now, watching []time.Time
	err           error
}

func (l *looks) WithdrawStale(_ context.Context, now, watching time.Time) error {
	l.now, l.watching = append(l.now, now), append(l.watching, watching)

	return l.err
}

// The job looks at once and then every five seconds, counts from its own start,
// says a failure once, and looks no more after its stop.
func TestWatch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logged strings.Builder

		seen := &looks{err: errLook}
		start := time.Now()
		stop := workers.Watch(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)), seen)

		time.Sleep(16 * time.Second)
		synctest.Wait()
		stop()
		time.Sleep(time.Minute)

		if len(seen.now) != 4 || !seen.now[0].Equal(start) ||
			!seen.now[3].Equal(start.Add(15*time.Second)) || !seen.watching[3].Equal(start) {
			t.Errorf("got the looks %v since %v", seen.now, seen.watching)
		}

		if lines := strings.Count(logged.String(), "\n"); lines != 1 {
			t.Errorf("got %d lines: %s", lines, logged.String())
		}
	})
}
