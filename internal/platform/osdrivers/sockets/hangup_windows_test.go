// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// Nothing asks Windows yet, so a caller must not take a client for gone.
func TestHungUp(t *testing.T) {
	t.Parallel()

	if sockets.HungUp(nil) {
		t.Error("HungUp returned true")
	}
}
