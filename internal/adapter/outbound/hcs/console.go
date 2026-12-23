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

// virtualMachines is the group of the accounts that Windows makes for VMs.
const virtualMachines = "S-1-5-83-0"

// listenConsole serves the pipe that the guest's serial port writes to, and
// copies one connection to console. Closing the listener ends an unused pipe.
func listenConsole(pipe, account string, console io.Writer) (net.Listener, error) {
	var options winio.PipeConfig

	options.SecurityDescriptor = "D:P(A;;GA;;;" + account + ")(A;;GA;;;" + virtualMachines + ")"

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
