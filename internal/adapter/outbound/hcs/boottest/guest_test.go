// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

// This file holds all that the test knows about the connection to the guest's
// program, so that a change to the connection stays in it.

package boottest_test

import (
	"fmt"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const guestPort = 29173 // The port that the published guest dials.

type guest struct{ session rpc.Session }

// connect waits for the guest to dial in and answer its first call.
func connect(t *testing.T, listener net.Listener) guest {
	t.Helper()

	// The listener has no deadline, so closing it is what ends the wait.
	timer := time.AfterFunc(bootLimit, func() { _ = listener.Close() })
	defer timer.Stop()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("the guest didn't connect: %v", err)
	}

	session, err := rpc.New(conn, false)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	var empty rpc.Request

	health, err := session.Call("Health", empty, bootLimit)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = health.Close() }()

	frame, err := rpc.Read(health)
	if err != nil || frame.Kind != "done" {
		t.Fatalf("health: %s: %s: %v", frame.Kind, frame.Data, err)
	}

	return guest{session: session}
}

// shutdown asks the guest to sync its disks and power itself off.
func (g guest) shutdown() error {
	err := g.session.Shutdown(rpc.SaveLimit)
	if err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}
