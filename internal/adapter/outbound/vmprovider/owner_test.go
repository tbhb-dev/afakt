// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"crypto/rand"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestOwnerProtocol(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	addr := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: "unix"}

	listener, err := net.ListenUnix("unix", addr)
	if err != nil || listener == nil {
		t.Errorf("listen: %v", err)

		return
	}

	defer func() { _ = listener.Close() }()

	fence := new(authority)
	fence.owner = workload.Owner{WorkloadID: testWorkloadID, Generation: 1}

	var stops int

	stop := func(bool, net.Conn) { stops++ }

	handle := new(guest)
	handle.dir, handle.done, handle.key = dir, make(chan struct{}), make([]byte, control.KeySize)

	_, err = rand.Read(handle.key)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		owner workload.Owner
		op    byte
		want  error
	}{
		{workload.Owner{WorkloadID: "other", Generation: 2}, 'B', workload.ErrStopped},
		{workload.Owner{WorkloadID: "other", Generation: 1}, 'K', workload.ErrStopped},
		{workload.Owner{WorkloadID: testWorkloadID, Generation: 2}, 'B', nil},
	} {
		handle.owner = test.owner
		_ = listener.SetDeadline(time.Now().Add(stopLimit))

		result := make(chan error, 1)
		go func() { result <- handle.authorize(t.Context(), test.op) }()

		conn, err := listener.AcceptUnix()
		if err != nil || conn == nil {
			t.Errorf("accept owner connection: %v", err)

			return
		}

		authOwnerRequest(conn, handle.key, stop, fence)

		err = <-result
		if !errors.Is(err, test.want) {
			t.Fatalf("%c with %+v: got %v, want %v", test.op, test.owner, err, test.want)
		}
	}

	checkOwnerProtocolState(t, fence, handle.owner, stops)
}

func authOwnerRequest(conn net.Conn, key []byte, stop stopFunc, fence *authority) {
	control.Authenticate(conn, key, func(conn net.Conn, opcode byte) {
		handleRequest(conn, opcode, stop, fence)
	})
}

func checkOwnerProtocolState(t *testing.T, fence *authority, owner workload.Owner, stops int) {
	t.Helper()

	if fence.owner != owner || fence.stopping || stops != 0 {
		t.Fatal("wrong workload changed supervisor authority")
	}
}

type authorityState struct {
	owner    workload.Owner
	adopted  bool
	stopping bool
}

// discardConn returns a pipe connection that drops everything written to it,
// and a function that closes both ends and waits for the reader to exit.
func discardConn() (net.Conn, func()) {
	local, remote := net.Pipe()
	done := make(chan struct{})

	go func() {
		defer close(done)

		_, _ = io.Copy(io.Discard, remote)
	}()

	return local, func() {
		_ = local.Close()
		_ = remote.Close()

		<-done
	}
}

func adoptAuthority(before authorityState, candidate workload.Owner) authorityState {
	if candidate.Generation < before.owner.Generation {
		return before
	}

	if before.adopted && candidate == before.owner {
		return before
	}

	before.owner, before.adopted = candidate, true

	return before
}

func expectedAuthority(
	before authorityState, opcode byte, candidate workload.Owner,
) (authorityState, bool) {
	if before.stopping && opcode != 'K' {
		return before, false
	}

	if candidate.WorkloadID != before.owner.WorkloadID {
		return before, false
	}

	switch opcode {
	case 'B':
		return adoptAuthority(before, candidate), false
	case 'S', 'K':
		if candidate != before.owner {
			return before, false
		}

		before.stopping = true

		return before, true
	default:
		return before, false
	}
}

func checkAuthorityStep(
	draw *rapid.T, fence *authority, conn net.Conn, opcode byte, candidate workload.Owner,
) {
	before := authorityState{
		owner:    fence.owner,
		adopted:  fence.adopted,
		stopping: fence.stopping,
	}
	want, wantStop := expectedAuthority(before, opcode, candidate)

	gotStop := fence.apply(conn, [1]byte{opcode}, candidate)
	after := authorityState{
		owner:    fence.owner,
		adopted:  fence.adopted,
		stopping: fence.stopping,
	}

	recorded, err := readFence(fence.record)
	if gotStop != wantStop || after != want || after.owner.Generation < before.owner.Generation ||
		err != nil || recorded != after.owner {
		draw.Fatalf(
			"%c %+v after %+v: got %+v stop=%v fence=%+v (%v), want %+v stop=%v",
			opcode, candidate, before, after, gotStop, recorded, err, want, wantStop,
		)
	}
}

// Safety: the owner's generation never goes down, only the current owner can
// stop the workload, nobody adopts it once it stops, and the fence file always
// names the current owner.
func TestOnlyNewestOwner(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), fenceRecord)

	rapid.Check(t, func(draw *rapid.T) {
		start := workload.Owner{WorkloadID: testWorkloadID, Generation: 2}

		err := writeFence(path, start)
		if err != nil {
			draw.Fatal(err)
		}

		fence := new(authority)
		fence.owner, fence.record = start, path

		conn, closeConn := discardConn()

		defer closeConn()

		for range rapid.IntRange(1, 12).Draw(draw, "commands") {
			opcode := rapid.SampledFrom([]byte{'B', 'S', 'K'}).Draw(draw, "op")
			gen := rapid.Uint64Range(1, 5).Draw(draw, "generation")

			workloadID := start.WorkloadID
			if rapid.IntRange(1, 5).Draw(draw, "other") == 1 {
				workloadID = "other-workload"
			}

			checkAuthorityStep(
				draw,
				fence,
				conn,
				opcode,
				workload.Owner{WorkloadID: workloadID, Generation: gen},
			)
		}

		if !fence.apply(conn, [1]byte{'K'}, fence.owner) {
			draw.Fatalf("current owner %+v couldn't kill", fence.owner)
		}
	})
}
