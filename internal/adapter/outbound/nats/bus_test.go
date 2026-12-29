// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats_test

import (
	"context"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
)

func TestConnectAndStop(t *testing.T) {
	t.Parallel()

	bus, err := nats.Connect("", "", "")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(bus.Stop)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	if !bus.Connected(ctx) {
		t.Fatal("not connected")
	}

	bus.Stop()

	if bus.Connected(ctx) {
		t.Fatal("still connected after stop")
	}
}
