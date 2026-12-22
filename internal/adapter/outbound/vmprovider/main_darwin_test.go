// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private main process protocol.

import (
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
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

// The gate runs in this Mac's sh. The guest's busybox also reads a leading - as
// an option and drops --, but gives 126 rather than 127 for an empty word.
func TestGate(t *testing.T) {
	t.Parallel()

	plain := filepath.Join(t.TempDir(), "plain")

	err := os.WriteFile(plain, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		command []string
		status  int
		output  string
	}{
		// exec takes these two for options, so create refuses them.
		{name: "leading dash", command: []string{"-x"}, status: 2, output: "invalid option"},
		{name: "separator", command: []string{"--", "echo", "ran"}, status: 0, output: "ran\n"},
		{name: "empty word", command: []string{""}, status: 127, output: "not found"},
		{name: "missing", command: []string{"no-such-command"}, status: 127, output: "not found"},
		{name: "can't execute", command: []string{plain}, status: 126, output: "denied"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			argv := mainProcess(test.command)
			//nolint:gosec // The test chooses every argument.
			shell := exec.CommandContext(t.Context(), argv[0], argv[1:]...)
			shell.Stdin = strings.NewReader("\n")

			out, _ := shell.CombinedOutput()
			if shell.ProcessState.ExitCode() != test.status ||
				!strings.Contains(string(out), test.output) {
				t.Fatal(shell.ProcessState.ExitCode(), string(out))
			}
		})
	}
}

func TestRelease(t *testing.T) {
	t.Parallel()

	host, peer := net.Pipe()

	defer func() { _ = host.Close(); _ = peer.Close() }()

	released := make(chan error, 1)
	go func() { released <- release(host, true, false) }()

	line, lineErr := rpc.Read(peer)
	end, endErr := rpc.Read(peer)

	err := <-released
	if err != nil || lineErr != nil || endErr != nil ||
		line.Kind != "stdin" || string(line.Data) != "\n" || end.Kind != "eof" {
		t.Fatal(line, end, err, lineErr, endErr)
	}
}

// Input reaches the main process as sent. The end of the command that sends it
// is seen while the process reads nothing, and gets it TERM, then KILL.
func TestDisconnect(t *testing.T) {
	t.Parallel()

	input, inputEnd := io.Pipe()
	life, lifeEnd := io.Pipe()
	job, peer := net.Pipe()
	signals, removed := make(chan workload.Signal, 2), make(chan struct{})
	host := guestSession(t, func(_ net.Conn, _ string, req rpc.Request) error {
		signals <- req.Signal

		return nil
	})

	defer func() { _ = job.Close(); _ = peer.Close(); _ = inputEnd.Close() }()

	attached := attach(input, life, func() { close(removed) })
	go attached.relay(job)
	go attached.abandon(host, nil, time.Millisecond)

	go func() { _ = rpc.Send(inputEnd, rpc.Frame{Offset: 0, Kind: "eof", Data: nil}) }()

	frame, err := rpc.Read(peer)
	if err != nil || frame.Kind != "eof" || attached.left() {
		t.Fatal(frame, err)
	}

	// Nobody reads this frame.
	go func() { _ = rpc.Send(inputEnd, rpc.Frame{Offset: 0, Kind: "stdin", Data: nil}) }()

	_ = lifeEnd.Close()
	<-removed

	if first, second := <-signals, <-signals; first != workload.Terminate || second != workload.Kill {
		t.Fatal(first, second)
	}
}

// guestSession is the host's end of a session with a guest that handle answers.
func guestSession(t *testing.T, handle rpc.Handler) rpc.Session {
	t.Helper()

	near, far := net.Pipe()

	host, hostErr := rpc.New(near, false)
	peer, peerErr := rpc.New(far, true)
	if hostErr != nil || peerErr != nil {
		t.Fatal(hostErr, peerErr)
	}

	t.Cleanup(func() { _ = host.Close(); _ = peer.Close() })

	go func() { _ = peer.Serve(handle) }()

	return host
}

// A call that ends before the process does is made again from where it ended.
func TestFollow(t *testing.T) {
	t.Parallel()

	offsets := make(chan uint64, 2)
	host := guestSession(t, func(conn net.Conn, _ string, req rpc.Request) error {
		offsets <- req.Offset

		if req.Offset == 0 {
			return rpc.Send(conn, rpc.Frame{Kind: "stdout", Data: []byte("a"), Offset: 0})
		}

		return rpc.Send(conn, rpc.Frame{Kind: "exit", Data: []byte("7"), Offset: req.Offset})
	})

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

	var req rpc.Request

	job, err := host.Call("RunContainer", req, stopLimit)
	if err != nil || job == nil {
		t.Fatal(err)

		return
	}

	follow(host, req, job, folder)

	status, ended, err := local.Exited("workload")
	if status != 7 || !ended || err != nil || <-offsets != 0 || <-offsets != 1 {
		t.Fatal(status, ended, err)
	}
}

func TestFollowFailsGuest(t *testing.T) {
	t.Parallel()

	host := guestSession(t, func(conn net.Conn, _ string, _ rpc.Request) error {
		return rpc.Send(conn, rpc.Frame{Kind: "exit", Data: []byte("seven"), Offset: 0})
	})
	folder := t.TempDir()

	var req rpc.Request

	job, err := host.Call("RunContainer", req, stopLimit)
	if err != nil || job == nil {
		t.Fatal(err)

		return
	}

	follow(host, req, job, folder)

	_, err = os.Lstat(filepath.Join(folder, exitedRecord))
	if !errors.Is(err, os.ErrNotExist) || !host.IsClosed() {
		t.Fatal("status recorded or session open:", err)
	}
}
