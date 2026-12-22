// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/control"
)

// Check each parent before creating anything inside it.
func socketDirectory(path string) error {
	err := os.Mkdir(path, privateDir)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("create socket directory: %w", err)
	}

	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open socket directory %q: %w", path, err)
	}
	defer func() { _ = unix.Close(fd) }()

	var stat unix.Stat_t

	err = unix.Fstat(fd, &stat)
	if err != nil {
		return fmt.Errorf("inspect socket directory %q: %w", path, err)
	}

	if int(stat.Uid) != os.Geteuid() || os.FileMode(stat.Mode).Perm() != privateDir {
		return fmt.Errorf("socket directory %q must belong to you and have mode 0700: %w", path, os.ErrPermission)
	}

	return nil
}

func (plan boot) bind(handle func(net.Conn, byte)) (func(), error) {
	path := cmp.Or(plan.Socket, "control")

	if plan.Socket != "" {
		dir := filepath.Dir(path)
		for _, folder := range []string{filepath.Dir(dir), dir} {
			err := socketDirectory(folder)
			if err != nil {
				return nil, err
			}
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
