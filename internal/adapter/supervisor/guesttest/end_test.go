// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

// The exit code arrives once, and before Ended closes, however slow its receiver
// is.
func TestExited(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := boot(t)
		slow := make(chan struct{})
		machine.config.Exited = func(code int) {
			<-slow

			machine.exited <- code
		}
		guest, session := machine.up(t)
		//nolint:exhaustruct_v5 // report has the name
		report(t, session, guestv1.ContainerExitedParams{
			RequestId: <-machine.started, Reason: guestv1.ExitReasonExited, Code: new(3),
		})

		// synctest.Wait can't follow this: the end of a session waits for its
		// streams with a mutex.
		_ = session.Close()

		select {
		case <-guest.Ended():
			t.Error("ended before the exit code arrived")
		default:
		}

		close(slow)
		<-guest.Ended()

		if len(machine.exited) != 1 || <-machine.exited != 3 {
			t.Error("no exit code, or another one")
		}

		guest.Close()
	})
}

// A main process that nobody knows the end of makes the guest useless, and the
// end of the session changes nothing about the reason.
func TestLost(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := boot(t)
		guest, session := machine.up(t)
		//nolint:exhaustruct_v5 // no code
		report(t, session, guestv1.ContainerExitedParams{
			RequestId: <-machine.started, Reason: guestv1.ExitReasonLost,
		})

		<-guest.Ended()

		why := guest.Err()

		guest.Close()

		if !strings.Contains(why.Error(), "can't say how") || !errors.Is(guest.Err(), why) ||
			len(machine.exited) != 0 {
			t.Errorf("ended: %v, then %v, %d exit codes", why, guest.Err(), len(machine.exited))
		}
	})
}

// With OnAttach, nothing starts, so an exit breaks the rules.
func TestWaitsForAttach(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := boot(t)
		machine.config.OnAttach = func() bool { return true }
		guest, session := machine.up(t)

		time.Sleep(time.Hour)

		select {
		case <-machine.started:
			t.Error("the main process started")
		case <-guest.Ended():
			t.Errorf("ended: %v", guest.Err())
		default:
		}

		//nolint:exhaustruct_v5 // report has the name
		report(t, session, guestv1.ContainerExitedParams{
			RequestId: "c_00000000000000000000000000",
			Reason:    guestv1.ExitReasonExited, Code: new(0),
		})

		<-guest.Ended()

		if !errors.Is(guest.Err(), guestconn.ErrViolation) || len(machine.exited) != 0 {
			t.Errorf("ended: %v", guest.Err())
		}

		guest.Close()
	})
}

// Close ends a running guest, also from two places at once and again later.
func TestClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		guest, session := boot(t).up(t)

		go guest.Close()

		guest.Close()

		select {
		case <-guest.Ended():
		default:
			t.Error("the session runs on after Close")
		}

		guest.Close()

		_, err := session.Dial(t.Context(), "model.test", 443)
		if err == nil || !errors.Is(guest.Err(), guestconn.ErrStopped) {
			t.Errorf("tunnel: %v, ended: %v", err, guest.Err())
		}
	})
}
