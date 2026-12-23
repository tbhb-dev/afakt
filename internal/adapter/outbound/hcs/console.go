// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/Microsoft/go-winio"
)

const (
	// consoleBacklog is how much output waits for a slow console before more is
	// lost.
	consoleBacklog = 1 << 20
	consoleChunk   = 4096
)

// dialConsole connects to the pipe of the guest's serial port and copies what it
// carries to console. Windows makes the pipe, with its own access list, when it
// creates the VM, so this comes before the VM's start. Closing the result ends
// the copy.
func dialConsole(ctx context.Context, pipe string, console io.Writer) (io.Closer, error) {
	conn, err := winio.DialPipeContext(ctx, pipe)
	if err != nil {
		return nil, fmt.Errorf("connect to the console: %w", err)
	}

	go forward(console, conn)

	return conn, nil
}

// forward copies the guest's output to console until a read fails. It never makes
// the guest wait: while console is slow, it keeps up to consoleBacklog bytes and
// drops what comes after.
func forward(console io.Writer, guest io.Reader) {
	var (
		lock    sync.Mutex
		pending []byte
	)

	more := make(chan struct{}, 1)
	defer close(more)

	go func() {
		for range more {
			lock.Lock()
			data := pending
			pending = nil
			lock.Unlock()

			_, _ = console.Write(data)
		}
	}()

	buffer := make([]byte, consoleChunk)

	for {
		n, err := guest.Read(buffer)

		lock.Lock()

		pending = append(pending, buffer[:min(n, consoleBacklog-len(pending))]...)
		lock.Unlock()

		select {
		case more <- struct{}{}:
		default:
		}

		if err != nil {
			return
		}
	}
}
