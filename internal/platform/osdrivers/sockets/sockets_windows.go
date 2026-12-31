// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"context"
	"errors"
	"net"
)

func listen(ctx context.Context, path string) (net.Listener, error) {
	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "unix", path)

	return listener, errors.Join(err)
}

func peer(uintptr) (int, error) { return 0, errors.ErrUnsupported }
