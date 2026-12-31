// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

// A stop during the boot counts as saved only if no user code can have run, or once
// the guest has saved. The caller always gets its answer in time.
func TestStopDuringBoot(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		signedIn bool
		ready    time.Duration // When the guest has started its container.
		save     func(context.Context) error
		stuck    bool // The boot can't be canceled.
		reply    string
		took     time.Duration
	}{
		"before the sign-in": {false, never, nil, false, "Ss", 0},
		"stuck early":        {false, never, nil, true, "Ss", abortLimit},
		"unanswered start":   {true, never, nil, false, "Su", bootGrace},
		"stuck start": {
			true, never, nil, true, "Su", bootGrace + abortLimit,
		},
		"started, saved":   {true, time.Second, saves, false, "Ss", time.Second + powerLimit},
		"started, unsaved": {true, time.Second, fails, false, "Su", time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				room, stopping := newReception(), newHalt()
				machine := newEndingVM()
				local, remote := net.Pipe()
				began := time.Now()

				room.signedIn.Store(test.signedIn)

				go func() { stopping.request(false, local); _ = local.Close() }()

				ended := make(chan error, 1)

				run := testBoot(room, test.ready, test.stuck, func() error {
					return supervise(machine, guestThat(test.save), stopping, io.Discard)
				})
				go func() { ended <- stopping.see(room, run) }()

				reply, _ := io.ReadAll(remote)
				err := <-ended

				if took := time.Since(
					began,
				); string(reply) != test.reply || err != nil ||
					took != test.took {
					t.Fatalf("reply %q after %v: %v", reply, took, err)
				}

				time.Sleep(never) // For a boot that's stuck.
			})
		})
	}
}

func testBoot(
	room *reception,
	ready time.Duration,
	stuck bool,
	supervise func() error,
) func(context.Context) error {
	return func(ctx context.Context) error {
		booted := time.After(ready)

		if stuck {
			<-booted
		}

		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err())
		case <-booted:
		}

		close(room.ready)

		return supervise()
	}
}

// A boot that fails says why, also if a stop comes too late for it. A forced stop
// doesn't wait for a start that hangs.
func TestBootFails(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		err := newHalt().see(newReception(), func(context.Context) error { return errFull })
		if !errors.Is(err, errFull) {
			t.Error(err)
		}

		stopping, room, began := newHalt(), newReception(), time.Now()
		room.signedIn.Store(true)
		stopping.request(true, nil)

		err = stopping.see(room, func(context.Context) error {
			time.Sleep(time.Hour)

			return nil
		})
		if err != nil || stopping.saved || time.Since(began) != abortLimit {
			t.Errorf("a forced stop took %v: %v", time.Since(began), err)
		}

		time.Sleep(time.Hour) // For the boot that hangs.
	})
}
