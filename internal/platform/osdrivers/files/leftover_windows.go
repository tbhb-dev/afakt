// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// A local program answers at once, or refuses at once.
const answerLimit = time.Second

func removeLeftoverSocket(ctx context.Context, path string) error {
	const doing = "remove a leftover socket"

	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return wrap(doing, err)
	}

	if info.Mode()&os.ModeSocket == 0 {
		return nil
	}

	probe, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	conn, err := sockets.Dial(probe, path)
	if err == nil {
		return wrap(doing, conn.Close())
	}

	// Any other failure says nothing about whether a program has the socket.
	if !errors.Is(err, windows.WSAECONNREFUSED) {
		return wrap(doing, err)
	}

	return wrap(doing, os.Remove(path))
}
