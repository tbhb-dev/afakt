// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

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

	t      *testing.T
	router *control.Router
	exits  chan int // the main process's exit code
}

// connect waits for the guest to sign in, and makes its container. A main process
// waits for expectMain. Without a Dial, the host refuses each connection.
func connect(t *testing.T, listener net.Listener, config supervisor.Config) (guest, error) {
	t.Helper()

	exits := make(chan int, 1)
	config.Exited = func(code int) { exits <- code }

	if !config.Create.Hold {
		config.OnAttach = func() bool { return true }
	}

	connected, err := supervisor.Start(t.Context(), listener, config)
	if err != nil {
		return guest{}, fmt.Errorf("start: %w", err)
	}

	t.Cleanup(connected.Close)

	router, err := control.NewRouter(connected, slog.Default())
	if err != nil {
		return guest{}, fmt.Errorf("router: %w", err)
	}

	return guest{Guest: connected, t: t, router: router, exits: exits}, nil
}

// call sends one request to the router, as a client of the control socket.
func (g guest) call(method string, params any) (*control.Stream, error) {
	near, far := net.Pipe()
	go g.router.Serve(g.t.Context(), far)

	err := control.Call(g.t.Context(), near, method, params, nil)

	return control.NewStream(near), err //nolint:wrapcheck // The test prints it as it is.
}

// command has an ID of its own.
func command(args ...string) guestv1.ExecParams {
	return guestv1.ExecParams{ //nolint:exhaustruct_v5 // the required ones
		Id: rand.Text(), Tunnel: control.TunnelIDs(),
		//nolint:exhaustruct_v5 // no variables
		Command: guestv1.Command{Args: args, Dir: new("/workspace")},
	}
}

// begin starts a process with exec or attach.
func (g guest) begin(method string, params any) *control.Stream {
	g.t.Helper()

	stream, err := g.call(method, params)
	if err != nil || stream == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(fmt.Sprint("start a process: ", err))
	}

	return stream
}

// expect starts a process, and compares how it ends.
func (g guest) expect(want, input, method string, params any) {
	g.t.Helper()
	g.expectEnd(want, input, g.begin(method, params))
}

// expectEnd sends a process its input, and compares its output, its error output, its
// exit code, and the error.
func (g guest) expectEnd(want, input string, stream *control.Stream) {
	g.t.Helper()

	var out, errs strings.Builder

	_, _ = stream.Write([]byte(input))
	_ = stream.CloseWrite()
	code, err := stream.Copy(&out, &errs)
	_ = stream.Close()

	if got := fmt.Sprintf("%q %q %d %v", out.String(), errs.String(), code, err); got != want {
		g.t.Errorf("got %.200s, want %.200s", got, want)
	}
}

// expectMain starts the main process.
func (g guest) expectMain(want string) {
	g.t.Helper()
	//nolint:exhaustruct_v5 // no _meta
	g.expect(want, "", "attach", guestv1.AttachParams{TaskId: "main", Tunnel: *control.TunnelIDs()})
}
