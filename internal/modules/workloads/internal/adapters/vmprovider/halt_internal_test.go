// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
)

// askHalt sends one operation as a client does. The supervisor has to accept it.
func askHalt(t *testing.T, stopping *halt, operation byte) net.Conn {
	t.Helper()

	request := make([]byte, control.KeySize+1)
	request[control.KeySize] = operation

	local, remote := net.Pipe()

	t.Cleanup(func() { _ = remote.Close() })

	go control.Authenticate(local, request[:control.KeySize], func(conn net.Conn, opcode byte) {
		handleRequest(conn, opcode, stopping.request)
	})

	var ack [1]byte

	_, err := remote.Write(request)
	if err == nil {
		_, err = io.ReadFull(remote, ack[:])
	}

	if err != nil || ack[0] != operation {
		t.Fatalf("%c: answer %q, %v", operation, ack, err)
	}

	return remote
}

// A save can take longer than a client has for its request.
func TestSaveOutlastsTheCommand(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopping := newHalt()
		shutdown := askHalt(t, stopping, 'S')

		time.AfterFunc(SaveLimit, func() { stopping.settle(true) })

		result, err := io.ReadAll(shutdown)
		if err != nil || string(result) != string(rune(savedResult)) {
			t.Fatalf("result of the shutdown: %q, %v", result, err)
		}
	})
}

// The supervisor doesn't leave a VM running, and reports one that failed.
func TestSuperviseEndsTheVM(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		failed bool
		want   error
	}{
		"saved and stuck": {failed: false, want: nil},
		"failed":          {failed: true, want: errVMFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			machine := new(endingVM)
			machine.exited = make(chan workloads.VMExit, 1)

			if test.failed {
				machine.exited <- workloads.VMExit{Status: -1, Reason: workloads.VMFailed}
			}

			stopping := newHalt()
			stopping.stop()

			err := supervise(machine, guestThat(saves), stopping, io.Discard)
			// A VM that failed can win over the request, and then nothing saves.
			saved := test.failed || stopping.saved
			if !errors.Is(err, test.want) || !machine.destroyed.Load() || !saved {
				t.Fatalf("supervise: %v, destroyed %v", err, machine.destroyed.Load())
			}
		})
	}

	t.Run("signed in", func(t *testing.T) {
		t.Parallel()
		checkGuestFinish(t, nil)
	})
	t.Run("boot canceled", func(t *testing.T) {
		t.Parallel()
		checkGuestFinish(t, context.Canceled)
	})
}

func checkGuestFinish(t *testing.T, bootErr error) {
	t.Helper()

	var plan boot

	room, stopping := newReception(), newHalt()
	stopping.force()
	stopping.stop()

	machine := new(endingVM)
	machine.exited = make(chan workloads.VMExit, 1)

	var attached attachment

	finish := plan.finish(room, attached, stopping)

	over := make(chan struct{})
	defer close(over)

	err := finish(
		machine,
		guestThat(saves),
		newMainExit(),
		over,
		nil,
		func() error { return bootErr },
	)
	if !errors.Is(err, bootErr) {
		t.Fatalf("finish after sign-in: %v, want %v", err, bootErr)
	}

	ready := false

	select {
	case <-room.ready:
		ready = true
	default:
	}

	if started := bootErr == nil; ready != started || machine.destroyed.Load() != started {
		t.Fatalf(
			"boot error %v: room ready %v, destroyed %v",
			bootErr,
			ready,
			machine.destroyed.Load(),
		)
	}
}
