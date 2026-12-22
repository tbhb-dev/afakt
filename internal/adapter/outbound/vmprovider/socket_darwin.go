// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
)

func (plan boot) bind(handle func(net.Conn, byte)) (func(), error) {
	path := plan.Socket
	if path == "" {
		path = "control"
	} else {
		err := os.MkdirAll(filepath.Dir(path), privateDir)
		if err != nil {
			return nil, errors.Join(err)
		}
	}

	listener, err := new(net.ListenConfig).Listen(context.Background(), "unix", path)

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

		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				closeSocket()

				return
			case <-ticker.C:
				_, statErr := os.Lstat(plan.Socket)
				if !errors.Is(statErr, os.ErrNotExist) {
					continue
				}

				closeSocket()

				replacement, bindErr := plan.bind(handle)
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
