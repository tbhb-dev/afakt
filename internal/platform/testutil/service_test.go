// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	testkit "go.tbhb.dev/afakt/internal/platform/testutil"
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

// A log line that isn't JSON, such as the start of a panic, stays in the error with what follows it.
func TestAwaitTCPShowsTheLineItCannotRead(t *testing.T) {
	t.Parallel()

	const crash = "panic: boom\n\ngoroutine 1 [running]:\nmain.main()\n"

	reader, writer := io.Pipe()

	go func() {
		// The text arrives in pieces, as a crash writes it.
		_, _ = io.WriteString(writer, start+crash[:13])
		_, _ = io.WriteString(writer, crash[13:])
	}()

	_, _, err := testkit.AwaitTCP(reader)
	if err == nil || !strings.Contains(err.Error(), "panic: boom") ||
		!strings.Contains(err.Error(), "goroutine 1 [running]") ||
		strings.Contains(err.Error(), `"service"`) {
		t.Errorf("the error doesn't show the line: %v", err)
	}

	// A log that ends at once is shown whole, without the wait.
	_, _, err = testkit.AwaitTCP(strings.NewReader(crash))
	if err == nil || !strings.Contains(err.Error(), "main.main()") {
		t.Errorf("the error doesn't show the end of the log: %v", err)
	}

	// A log that ends gives the plain error.
	_, _, err = testkit.AwaitTCP(strings.NewReader(start))
	if err == nil || !errors.Is(err, io.EOF) {
		t.Errorf("got %v", err)
	}
}
