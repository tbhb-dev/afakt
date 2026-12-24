// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	domain "go.tbhb.dev/afakt/internal/domain/workload"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

func TestIsViolation(t *testing.T) {
	t.Parallel()

	for want, reasons := range map[bool][]error{
		true: {guestconn.ErrLimit, guestconn.ErrStream, guestconn.ErrViolation},
		false: {
			guestconn.ErrExecClosed, guestconn.ErrLost, guestconn.ErrNoAnswer, guestconn.ErrNoHello,
			guestconn.ErrNotSent, guestconn.ErrSessionEnded, guestconn.ErrSlow, guestconn.ErrStopped,
			guestconn.ErrSuperseded, new(guestconn.GuestError), shared.ErrNegotiation, shared.ErrProof, io.EOF,
		},
	} {
		for _, reason := range reasons {
			for _, form := range []error{
				reason,
				fmt.Errorf("session: %w", reason),
				fmt.Errorf("%w: %w", reason, io.ErrUnexpectedEOF),
				errors.Join(io.EOF, reason),
			} {
				if got := guestconn.IsViolation(form); got != want {
					t.Errorf("IsViolation(%v) = %t, want %t", form, got, want)
				}
			}
		}
	}

	if guestconn.IsViolation(nil) {
		t.Error("IsViolation(nil) = true")
	}
}

// How the reasons that one boot's connections end with add up.
func ExampleIsViolation() {
	var violations domain.ViolationCounter

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	for _, reason := range []error{
		guestconn.ErrStream, guestconn.ErrSlow, guestconn.ErrLimit, io.EOF, guestconn.ErrViolation,
	} {
		now = now.Add(time.Minute)

		if !guestconn.IsViolation(reason) {
			fmt.Printf("not counted: %v\n", reason)

			continue
		}

		fmt.Printf("counted, act=%t: %v\n", violations.Record(now), reason)
	}
	// Output:
	// counted, act=false: guest opened a stream that isn't allowed
	// not counted: guest was too slow on the control stream
	// counted, act=false: guest exceeded a connection limit
	// not counted: EOF
	// counted, act=true: guest broke the rules of the control stream
}
