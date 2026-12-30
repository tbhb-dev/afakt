// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/events/nats"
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

// The error of a failed connection names neither the address nor its password. NATS
// quotes both for a port that isn't a number.
func TestConnectFails(t *testing.T) {
	t.Parallel()

	bus, err := nats.Connect("nats://user:secret@127.0.0.1:port", "", "")
	if err == nil {
		bus.Stop()
		t.Fatal("connected to a port that isn't a number")
	}

	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Error("the error names the address:", err)
	}
}
