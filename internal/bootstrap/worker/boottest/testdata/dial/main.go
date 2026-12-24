// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command dial connects to the host control port repeatedly, closing each connection.
package main

import (
	"fmt"
	"os"

	"github.com/mdlayher/vsock"
)

const (
	hostCID     = 2
	controlPort = 29173
	attempts    = 200
)

func main() {
	connected := 0

	for range attempts {
		conn, err := vsock.Dial(hostCID, controlPort, nil)
		if err != nil {
			continue
		}

		connected++

		_ = conn.Close()
	}

	_, _ = fmt.Fprintln(os.Stdout, "connected", connected)
}
