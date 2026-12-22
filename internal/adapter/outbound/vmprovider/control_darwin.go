// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

const (
	keySize = 32
	// pendingLimit bounds the connections that haven't sent their key yet.
	// Each holds a slot for at most a second.
	pendingLimit = 64
)

func acceptControl(ctx context.Context, listener net.Listener, key []byte, log io.Writer,
	handle func(net.Conn, byte),
) {
	pending := make(chan struct{}, pendingLimit)

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			_, _ = fmt.Fprintln(log, "accept control:", err)

			select {
			case <-ctx.Done():
				return
			case <-time.After(retryDelay):
				continue
			}
		}

		// Further clients wait in the socket backlog.
		select {
		case pending <- struct{}{}:
		case <-ctx.Done():
			_ = conn.Close()

			return
		}

		release := sync.OnceFunc(func() { <-pending })

		go func() {
			defer release()

			authenticate(conn, key, func(conn net.Conn, opcode byte) {
				release()
				handle(conn, opcode)
			})
		}()
	}
}

func authenticate(conn net.Conn, key []byte, handle func(net.Conn, byte)) {
	defer func() { _ = conn.Close() }()

	err := conn.SetReadDeadline(time.Now().Add(time.Second))
	if err != nil {
		return
	}

	var request [keySize + 1]byte

	_, err = io.ReadFull(conn, request[:])
	if err != nil || subtle.ConstantTimeCompare(request[:keySize], key) != 1 {
		return
	}

	if conn.SetReadDeadline(time.Time{}) == nil {
		handle(conn, request[keySize])
	}
}
