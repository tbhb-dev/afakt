// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats_test

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/nats"
)

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	const (
		subject = "hello"
		message = "world"
		timeout = 5 * time.Second
	)

	bus, err := nats.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(bus.Stop)

	received := make(chan string, 1)

	err = bus.Subscribe(subject, func(data []byte) { received <- string(data) })
	if err != nil {
		t.Fatal(err)
	}

	err = bus.Publish(subject, []byte(message))
	if err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-received:
		if got != message {
			t.Fatalf("received %q, want %q", got, message)
		}
	case <-time.After(timeout):
		t.Fatal("timed out waiting for message")
	}
}
