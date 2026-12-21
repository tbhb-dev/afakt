// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"encoding/json"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A supervisor started before workload ownership reads only the launch key.
func TestLegacyOwnerProtocol(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	addr := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: "unix"}

	listener, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	_ = listener.SetDeadline(time.Now().Add(stopLimit))

	handle := new(guest)
	handle.dir = dir
	handle.owner = workload.Owner{WorkloadID: "workload", Generation: 2}
	handle.done = make(chan struct{})

	result := make(chan error, 1)
	go func() { result <- handle.authorize(t.Context(), 'B') }()

	conn, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(stopLimit))

	var op [2]byte

	_, err = io.ReadFull(conn, op[:])
	if err != nil || string(op[:]) != "FB" {
		t.Fatalf("bind request: %q, %v", op, err)
	}

	var legacy struct {
		LaunchID   string `json:"launch"`
		Generation uint64 `json:"generation"`
	}

	err = json.NewDecoder(conn).Decode(&legacy)
	if err != nil || legacy.LaunchID != "workload" || legacy.Generation != 2 {
		t.Fatalf("legacy owner: %+v, %v", legacy, err)
	}

	_, err = conn.Write([]byte{'B'})
	if err != nil {
		t.Fatal(err)
	}

	err = <-result
	if err != nil {
		t.Fatal(err)
	}
}
