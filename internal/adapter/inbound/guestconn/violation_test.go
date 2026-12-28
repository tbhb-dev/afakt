// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

func TestIsViolation(t *testing.T) {
	t.Parallel()

	for want, reasons := range map[bool][]error{
		true: {guestconn.ErrLimit, guestconn.ErrStream, guestconn.ErrViolation},
		false: {
			guestconn.ErrExecClosed, guestconn.ErrLost, guestconn.ErrNoAnswer, guestconn.ErrNoHello,
			guestconn.ErrNotSent, guestconn.ErrSessionEnded, guestconn.ErrStopped,
			guestconn.ErrSuperseded, new(guestconn.GuestError), shared.ErrNegotiation, io.EOF,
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
