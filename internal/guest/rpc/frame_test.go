// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestLimits(t *testing.T) {
	t.Parallel()

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], 65541)

	_, err := rpc.Read(bytes.NewReader(header[:]))
	if !errors.Is(err, rpc.ErrSize) {
		t.Fatal(err)
	}

	console := rpc.Console{Destination: io.Discard}
	for range 8 {
		_, err = console.Write(header[:])
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err = console.Write(header[:])
	if !errors.Is(err, rpc.ErrFlood) {
		t.Fatal(err)
	}
}

func TestWatchdog(t *testing.T) {
	t.Parallel()

	left, right := net.Pipe()

	host, err := rpc.New(left, false)
	if err != nil {
		t.Fatal(err)
	}

	guest, err := rpc.New(right, true)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	done := make(chan struct{})
	defer close(done)

	go func() {
		_ = guest.Serve(func(_ net.Conn, op string, _ rpc.Request) error {
			if op == "Shutdown" {
				<-done
			}

			return nil
		})
	}()

	stopped := make(chan struct{})
	start := time.Now()

	err = host.Shutdown(func() { close(stopped) })
	if err == nil {
		t.Fatal("ignored shutdown succeeded")
	}

	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("watchdog missed shutdown")
	}

	if elapsed := time.Since(start); elapsed < time.Second || elapsed > 2*time.Second {
		t.Fatal(elapsed)
	}
}
