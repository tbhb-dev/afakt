// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// This file holds all that the test knows about the connection to the guest's
// program, so that a change to the connection stays in it.

package boottest_test

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
)

const guestPort = 29173 // The port that the guest dials.

// guest is a signed-in guest, whose commands go through a control socket's router.
type guest struct {
	*supervisor.Guest

	router *control.Router
}

// connect waits for the guest to sign in, and makes its container.
func connect(t *testing.T, listener net.Listener, config supervisor.Config) (guest, error) {
	t.Helper()

	connected, err := supervisor.Start(t.Context(), listener, config)
	if err != nil {
		return guest{}, fmt.Errorf("start: %w", err)
	}

	t.Cleanup(connected.Close)

	router, err := control.NewRouter(connected, slog.Default())
	if err != nil {
		return guest{}, fmt.Errorf("router: %w", err)
	}

	return guest{Guest: connected, router: router}, nil
}

// run gives input to one command in the container, as a client of the control
// socket, and returns its output and exit code.
func (g guest) run(t *testing.T, input string, args ...string) (string, int) {
	t.Helper()

	near, far := net.Pipe()
	go g.router.Serve(t.Context(), far)

	params := guestv1.ExecParams{ //nolint:exhaustruct_v5 // the required ones
		Id: rand.Text(), Tunnel: control.TunnelIDs(),
		Command: guestv1.Command{Args: args}, //nolint:exhaustruct_v5 // the command alone
	}

	err := control.Call(t.Context(), near, "exec", params, nil)
	if err != nil {
		t.Fatal(err)
	}

	stream := control.NewStream(near)
	defer func() { _ = stream.Close() }()

	_, err = stream.Write([]byte(input))
	if err == nil {
		err = stream.CloseWrite()
	}

	if err != nil {
		t.Fatal(err)
	}

	var output strings.Builder

	code, err := stream.Copy(&output, &output)
	if err != nil {
		t.Fatalf("%v, after %q", err, output.String())
	}

	return output.String(), code
}
