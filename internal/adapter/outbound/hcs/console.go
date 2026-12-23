// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs

import (
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/Microsoft/go-winio"
)

const (
	// consoleBacklog is how much output waits for a slow console before more is
	// lost.
	consoleBacklog = 1 << 20
	consoleChunk   = 4096
)

// listenConsole serves the pipe that the guest's serial port writes to, and
// copies one connection to console. account is the SID that owns the pipe, and vm
// the SID of the account that Windows makes for this VM alone, which may only
// read and write. Closing the listener ends an unused pipe.
func listenConsole(pipe, account, vm string, console io.Writer) (net.Listener, error) {
	var options winio.PipeConfig

	options.SecurityDescriptor = "D:P(A;;GA;;;" + account + ")(A;;GRGW;;;" + vm + ")"

	listener, err := winio.ListenPipe(pipe, &options)
	if err != nil {
		return nil, fmt.Errorf("listen for the console: %w", err)
	}

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		defer func() { _ = conn.Close() }()

		forward(console, conn)
	}()

	return listener, nil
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
