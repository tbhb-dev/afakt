// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestrules_test

import (
	"errors"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
)

func TestSignal(t *testing.T) {
	t.Parallel()

	for message, want := range map[string]error{
		`{"signal":"TERM","container":"main"}`:               nil,
		`{"signal":"TERM","task_id":"a"}`:                    nil,
		`{"signal":"TERM"}`:                                  wire.ErrInvalid,
		`{"signal":"TERM","container":"main","task_id":"a"}`: wire.ErrInvalid,
	} {
		params, err := wire.Decode[guestv1.SignalParams]([]byte(message))
		if err != nil {
			t.Fatal(err)
		}

		err = guestrules.Signal(params)
		if !errors.Is(err, want) {
			t.Errorf("Signal(%s) = %v, want %v", message, err, want)
		}
	}
}
