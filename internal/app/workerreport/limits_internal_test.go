// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// workerOn starts a worker on these folders, and returns what ends it.
func workerOn(t *testing.T, folders Folders) func() {
	t.Helper()

	sender := &stopping{noEnds: noEnds{}, stops: nil, lose: false, acked: nil}
	reporter := serving().reporter()
	reporter.Folders, reporter.Sender, reporter.Ends = folders, sender, sender
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		reporter.Run(ctx, slog.New(slog.DiscardHandler))
	}()

	return func() { cancel(); <-done }
}

const limit, later = time.Minute, time.Hour

// limited is a start with limits, and how the worker finds it.
type limited struct {
	deadline, expires time.Duration
	booting, off      bool
	want              string
}

func (l limited) start() worker.Folder {
	start := liveStart(1)
	start.Marker = !l.booting

	if l.deadline > 0 {
		start.Deadline = time.Now().Add(l.deadline)
	}

	if l.expires > 0 {
		start.ExpiresAt = time.Now().Add(l.expires)
	}

	if l.off {
		start.Held, start.Unbooted = false, true
	}

	return start
}

// play runs a worker past the limit, and says what's wrong.
func (l limited) play(t *testing.T) string {
	t.Helper()

	folders := disksOf(l.start())

	if l.off {
		time.Sleep(2 * limit)
	}

	stop := workerOn(t, folders)

	defer stop()

	if !l.off {
		time.Sleep(limit - time.Second)
		synctest.Wait()

		if got := folders.look(0); got.Cause != nil || !got.Held {
			return "stopped early"
		}
	}

	time.Sleep(3 * time.Second)
	synctest.Wait()

	got := folders.look(0)
	reason := ""

	if got.Cause != nil {
		reason = got.Cause.Reason
	}

	if reason != l.want || got.Held && l.want != "" {
		return "ended with the reason " + reason
	}

	return ""
}

// Safety: a start isn't stopped before a limit of its receipt. Liveness: within
// two seconds after it, the start has the limit's reason and gets stopped, also
// during a boot and after a time in which the worker was off.
func TestLimits(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]limited{
		"the deadline":         {limit, later, false, false, worker.DeadlineReason},
		"the time to live":     {later, limit, false, false, worker.ExpiredReason},
		"during the boot":      {limit, 0, true, false, worker.DeadlineReason},
		"the worker was off":   {limit, 0, false, true, worker.DeadlineReason},
		"a start without them": {0, 0, false, false, ""},
	} {
		synctest.Test(t, func(t *testing.T) {
			fault := test.play(t)
			if fault != "" {
				t.Errorf("%s: %s", name, fault)
			}
		})
	}
}
