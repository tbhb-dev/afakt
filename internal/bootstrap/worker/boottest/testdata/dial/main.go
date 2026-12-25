// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command dial connects to the host control port repeatedly, closing each connection.
// It prints how many it got, and why the last failed one did.
package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/mdlayher/vsock"
)

const (
	hostCID     = 2
	controlPort = 29173
	attempts    = 200
)

func main() {
	connected := 0

	var reason syscall.Errno

	for range attempts {
		conn, err := vsock.Dial(hostCID, controlPort, nil)
		if err != nil {
			_ = errors.As(err, &reason)

			continue
		}

		connected++

		_ = conn.Close()
	}

	_, _ = fmt.Fprintf(os.Stdout, "connected %d, %v\n", connected, reason)
}
