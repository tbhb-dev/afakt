// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestrules checks what the schemas of the guest's messages can't
// state. The guest and the host both use it, after the typed decode.
package guestrules

import (
	"errors"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
)

var errTarget = errors.New("signal names one of container and task_id")

// Signal checks that params names one thing to signal. It returns
// wire.ErrInvalid otherwise.
func Signal(params guestv1.SignalParams) error {
	if (params.Container == nil) == (params.TaskId == nil) {
		return wire.Invalid(errTarget) //nolint:wrapcheck // It is wire.ErrInvalid with the text.
	}

	return nil
}
