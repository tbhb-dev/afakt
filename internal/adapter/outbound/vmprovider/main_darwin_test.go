// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private main process protocol.

import (
	"net"
	"os"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestMainProcess(t *testing.T) {
	t.Parallel()

	if got := mainProcess(nil); !slices.Equal(got, []string{"sleep", "infinity"}) {
		t.Fatal(got)
	}

	want := []string{"/bin/sh", "-c", gate, "sh", "echo", "-n", "a b"}
	if got := mainProcess([]string{"echo", "-n", "a b"}); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestRelease(t *testing.T) {
	t.Parallel()

	host, peer := net.Pipe()

	defer func() { _ = host.Close(); _ = peer.Close() }()

	released := make(chan error, 1)
	go func() { released <- release(host) }()

	line, lineErr := rpc.Read(peer)
	end, endErr := rpc.Read(peer)

	err := <-released
	if err != nil || lineErr != nil || endErr != nil ||
		line.Kind != "stdin" || string(line.Data) != "\n" || end.Kind != "eof" {
		t.Fatal(line, end, err, lineErr, endErr)
	}
}

// A call that ends before the process does is made again from where it ended.
func TestFollow(t *testing.T) {
	t.Parallel()

	near, far := net.Pipe()

	host, hostErr := rpc.New(near, false)
	peer, peerErr := rpc.New(far, true)
	if hostErr != nil || peerErr != nil {
		t.Fatal(hostErr, peerErr)
	}

	defer func() { _ = host.Close(); _ = peer.Close() }()

	offsets := make(chan uint64, 2)

	go func() {
		_ = peer.Serve(func(conn net.Conn, _ string, req rpc.Request) error {
			offsets <- req.Offset

			if req.Offset == 0 {
				return rpc.Send(conn, rpc.Frame{Kind: "stdout", Data: []byte("a"), Offset: 0})
			}

			return rpc.Send(conn, rpc.Frame{Kind: "exit", Data: []byte("7"), Offset: req.Offset})
		})
	}()

	var req rpc.Request

	job, err := host.Call("RunContainer", req, stopLimit)
	if err != nil {
		t.Fatal(err)
	}

	var local Provider

	local.State = t.TempDir()

	_, ended, err := local.Exited("workload")
	if ended || err != nil {
		t.Fatal("ended before it ran:", err)
	}

	folder := local.Folder("workload")

	err = os.Mkdir(folder, privateDir)
	if err != nil {
		t.Fatal(err)
	}

	follow(host, req, job, folder)

	status, ended, err := local.Exited("workload")
	if status != 7 || !ended || err != nil || <-offsets != 0 || <-offsets != 1 {
		t.Fatal(status, ended, err)
	}
}
