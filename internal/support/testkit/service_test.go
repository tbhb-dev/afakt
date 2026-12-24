// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit_test

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

const tcp = "127.0.0.1:4242"

func TestAwaitTCP(t *testing.T) {
	t.Parallel()

	for _, order := range [][]string{{"", tcp, "/tmp/server.sock"}, {"/tmp/server.sock", tcp}} {
		// A pipe has no buffer, so each write waits for a reader.
		reader, writer := io.Pipe()
		written := make(chan error, 1)

		go func() { written <- writeLog(writer, order) }()

		entry, ended, err := testkit.AwaitTCP(reader)
		if err != nil || entry.Address != tcp || entry.Service != "server" {
			t.Fatalf("order %q: %+v, %v", order, entry, err)
		}

		err = errors.Join(<-written, <-ended)
		if err != nil {
			t.Errorf("order %q: rest of the log: %v", order, err)
		}
	}

	_, _, err := testkit.AwaitTCP(strings.NewReader(`{"address":"/tmp/server.sock"}`))
	if err == nil {
		t.Error("found a TCP address in a log without one")
	}
}

func writeLog(writer io.WriteCloser, addresses []string) error {
	for _, address := range addresses {
		_, err := fmt.Fprintf(writer, "{\"service\":\"server\",\"address\":%q}\n", address)
		if err != nil {
			return fmt.Errorf("write: %w", err)
		}
	}

	return writer.Close() //nolint:wrapcheck // The test prints it.
}
