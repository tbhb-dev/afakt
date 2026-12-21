// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A supervisor started before workload ownership reads only the launch key.
func TestLegacyOwnerProtocol(t *testing.T) {
	t.Parallel()

	dir, err := os.MkdirTemp("/tmp", "afakt-owner-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_ = listener.SetDeadline(time.Now().Add(stopLimit))

	handle := &guest{dir: dir, owner: workload.Owner{WorkloadID: "workload", Generation: 2}, done: make(chan struct{})}
	result := make(chan error, 1)
	go func() { result <- handle.authorize(t.Context(), 'B') }()

	conn, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(stopLimit))

	var op [2]byte
	if _, err := io.ReadFull(conn, op[:]); err != nil || string(op[:]) != "FB" {
		t.Fatalf("bind request: %q, %v", op, err)
	}

	var legacy struct {
		LaunchID   string `json:"launch"`
		Generation uint64 `json:"generation"`
	}
	if err := json.NewDecoder(conn).Decode(&legacy); err != nil || legacy.LaunchID != "workload" || legacy.Generation != 2 {
		t.Fatalf("legacy owner: %+v, %v", legacy, err)
	}
	if _, err := conn.Write([]byte{'B'}); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
