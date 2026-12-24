// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal_test

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/linux/terminal"
)

// TestSignal needs a real signal, because only the system can end a wait early. It
// sends them until the read returns, which without one takes an hour.
func TestSignal(t *testing.T) {
	t.Parallel()

	input, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _ = input.Close(), typed.Close() }()

	thread, done := make(chan int), make(chan error, 1)

	go func() {
		runtime.LockOSThread() // It ends with the goroutine.

		thread <- unix.Gettid()

		_, err := terminal.Read(int(input.Fd()), time.Hour, make([]byte, 1))
		done <- err
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	for reader := <-thread; len(done) == 0 && ctx.Err() == nil; runtime.Gosched() {
		_ = unix.Tgkill(unix.Getpid(), reader, unix.SIGURG) // Go ignores this signal.
	}

	if len(done) == 0 {
		t.Fatal("the read went on after a signal")
	}

	err = <-done
	if err != nil {
		t.Errorf("a signal ended the read with %v", err)
	}
}
