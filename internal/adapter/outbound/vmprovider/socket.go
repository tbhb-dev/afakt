// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

// unixNet is the network of a control socket.
const unixNet = "unix"

func (plan boot) bind(handle func(net.Conn, byte)) (func(), error) {
	path := cmp.Or(plan.Socket, "control")

	if plan.Socket != "" {
		dir := filepath.Dir(path)
		runtime := filepath.Dir(dir)

		// The Linux fallback can be under a state base that doesn't exist yet.
		err := os.MkdirAll(filepath.Dir(runtime), privateDir)
		if err != nil {
			return nil, errors.Join(err)
		}

		// Check each parent before creating anything inside it.
		for _, folder := range []string{runtime, dir} {
			err := host.New().OwnedDir(folder)
			if err != nil {
				return nil, errors.Join(err)
			}
		}
	}

	listener, err := new(net.ListenConfig).Listen(context.Background(), unixNet, path)
	if err != nil {
		return nil, errors.Join(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go control.Accept(ctx, listener, plan.Key, os.Stderr, handle)

	return func() { cancel(); _ = listener.Close() }, nil
}

// listen replaces a socket removed by temporary directory cleanup. Closing
// the old listener leaves requests on established connections alone.
func (plan boot) listen(handle func(net.Conn, byte)) (func(), error) {
	closeSocket, err := plan.bind(handle)
	if err != nil || plan.Socket == "" {
		return closeSocket, err
	}

	stop, done := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(done)

		// ast-grep-ignore: fault-handling-003 -- Restores a removed control socket while the supervisor runs.
		for {
			select {
			case <-stop:
				closeSocket()

				return
			case <-time.After(time.Second):
				_, statErr := os.Lstat(plan.Socket)
				if !errors.Is(statErr, os.ErrNotExist) {
					continue
				}

				closeSocket()

				replacement, bindErr := plan.bind(handle)
				// ast-grep-ignore: fault-handling-002 -- The next check retries the repair of control-socket-removed.
				if bindErr != nil {
					slog.Error("restore control socket", "error", bindErr)

					continue
				}

				closeSocket = replacement
			}
		}
	}()

	return func() { close(stop); <-done }, nil
}
