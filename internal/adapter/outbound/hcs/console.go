// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs

import (
	"fmt"
	"io"
	"net"

	"github.com/Microsoft/go-winio"
)

// listenConsole serves the pipe that the guest's serial port writes to, and
// copies one connection to console. account is the SID that owns the pipe, and vm
// the SID of the account that Windows makes for this VM alone, which may only
// read and write. Closing the listener ends an unused pipe.
//
// The guest's serial output waits for console, so a Write to it mustn't block,
// as one to a pipe that nobody reads would. A file fits.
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

		_, _ = io.Copy(console, conn)
	}()

	return listener, nil
}
