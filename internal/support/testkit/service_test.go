// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

const (
	start = `{"service":"server"}` + "\n"
	tcp   = `{"service":"server","address":"127.0.0.1:4242"}` + "\n"
	unix  = `{"service":"server","address":"/tmp/server.sock"}` + "\n"
)

func TestAwaitTCP(t *testing.T) {
	t.Parallel()

	for _, log := range []string{start + tcp + unix, start + unix + tcp} {
		// A pipe has no buffer, so the write waits until someone read all of it.
		reader, writer := io.Pipe()
		written := make(chan error, 1)

		go func() {
			_, err := io.WriteString(writer, log)
			written <- errors.Join(err, writer.Close())
		}()

		entry, ended, err := testkit.AwaitTCP(reader)
		if err != nil || entry.Service != "server" || entry.Address != "127.0.0.1:4242" {
			t.Fatalf("%s: got %+v, %v", log, entry, err)
		}

		err = errors.Join(<-written, <-ended)
		if err != nil {
			t.Errorf("%s: %v", log, err)
		}
	}

	_, _, err := testkit.AwaitTCP(strings.NewReader(unix))
	if err == nil {
		t.Error("found a TCP address in a log without one")
	}
}
