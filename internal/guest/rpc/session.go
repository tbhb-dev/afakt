// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/hashicorp/yamux"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	slotsPerPeer = 16
	// hostLimit is how long the host waits for a write, or for the answer to a ping.
	hostLimit = 5 * time.Second
	// callLimit is the longest that a call can take.
	callLimit = time.Hour
	// clockLimit is how long a guest on a busy computer has to set its clock.
	clockLimit = 20 * time.Second
	doneKind   = "done" // The reply to a call that succeeded.
)

// SaveLimit is the longest a guest that answers has to sync its disks.
const SaveLimit = 10 * time.Second

var errShutdown = errors.New("shutdown refused")

// Request is the JSON payload of a versioned opening frame.
type Request struct {
	Command workload.Command `json:"command,omitzero"`
	Image   string           `json:"image,omitempty"`
	ID      string           `json:"id,omitempty"`
	Ref     string           `json:"ref,omitempty"`
	Root    bool             `json:"root,omitempty"`
	TTY     bool             `json:"tty,omitempty"`
	Docker  bool             `json:"docker,omitempty"`
	Signal  workload.Signal  `json:"signal,omitempty"`
	Port    uint16           `json:"port,omitempty"`
	Unix    int64            `json:"unix,omitempty"`
	Limit   int64            `json:"limit,omitempty"`
	Offset  uint64           `json:"offset,omitempty"`
}

// Session multiplexes calls and reverse connections over one VM socket.
type Session struct{ *yamux.Session }

// New starts the client half in the guest and the server half on the worker.
func New(conn io.ReadWriteCloser, guest bool) (Session, error) {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = slotsPerPeer
	cfg.ConnectionWriteTimeout = hostLimit
	cfg.LogOutput = io.Discard

	// A keepalive or a late stream acknowledgement that times out closes the
	// whole session, and a guest connects only once, so neither end runs them.
	// Each host call has its own deadline, and opening a stream waits while
	// AcceptBacklog opens are unanswered.
	cfg.EnableKeepAlive, cfg.StreamOpenTimeout = false, 0

	start := yamux.Server
	if guest {
		start = yamux.Client
		// A write that times out ends the output of a command. The guest needs no
		// limit for a supervisor that's gone, because its VM goes too.
		cfg.ConnectionWriteTimeout = callLimit
	}

	s, err := start(conn, cfg)

	return Session{s}, err
}

// Streams and the operations that drive bulk transfers can outlast a control call.
func operationTimeout(operation string) time.Duration {
	switch operation {
	case "RunContainer", "Exec", "DialPort", "WatchPorts",
		"PrepareWorkspace", "ExtractChanges", "Fetch", "Push", "EnsureImage", "Mirror":
		return callLimit
	case "Shutdown":
		return SaveLimit
	case "SyncClock":
		return clockLimit
	default:
		return time.Second
	}
}

// Call opens a stream with the shorter of timeout and the operation limit.
// The caller owns the stream.
func (s Session) Call(operation string, req Request, timeout time.Duration) (net.Conn, error) {
	payload, err := json.Marshal(req) //nolint:musttag // Command uses the shared workload schema.
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	conn, err := s.Open()
	if err != nil {
		return nil, fmt.Errorf("open stream: %w", err)
	}

	err = conn.SetDeadline(time.Now().Add(min(timeout, operationTimeout(operation))))
	if err == nil {
		err = Send(conn, Frame{Kind: "v1/" + operation, Data: payload, Offset: 0})
	}

	if err != nil {
		_ = conn.Close()

		return nil, err
	}

	return conn, nil
}

// Handler receives one validated opening frame.
type Handler func(net.Conn, string, Request) error

// Serve bounds the number of simultaneous handlers, including slow headers.
func (s Session) Serve(handle Handler) error {
	slots := make(chan struct{}, slotsPerPeer)

	for {
		conn, err := s.Accept()
		if err != nil {
			return fmt.Errorf("accept stream: %w", err)
		}

		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); serveStream(conn, handle) }()
		default:
			_ = conn.Close()
		}
	}
}

func serveStream(conn net.Conn, handle Handler) {
	defer func() { _ = conn.Close() }()

	err := conn.SetDeadline(time.Now().Add(time.Second))
	if err != nil {
		return
	}

	frame, err := Read(conn)
	if err != nil {
		return
	}

	operation, ok := strings.CutPrefix(frame.Kind, "v1/")

	var req Request
	if !ok || json.Unmarshal(frame.Data, &req) != nil { //nolint:musttag // Shared Command fields.
		return
	}

	err = conn.SetDeadline(time.Now().Add(operationTimeout(operation)))
	if err != nil {
		return
	}

	err = handle(conn, operation, req)
	switch operation {
	case "Mirror", "Fetch", "Push":
		return
	}

	var reply Frame

	reply.Kind = doneKind
	if err != nil {
		reply.Kind = "error"
		reply.Data = []byte(err.Error())
	}

	_ = Send(conn, reply)
}

// Answer reports success, then gives the caller 1 second to close the stream.
func Answer(conn net.Conn) {
	_ = Send(conn, Frame{Kind: doneKind, Data: nil, Offset: 0})
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	_, _ = io.Copy(io.Discard, conn)
}

// Bridge copies raw streams in both directions until either endpoint closes.
func Bridge(local, remote net.Conn) {
	defer func() { _ = local.Close(); _ = remote.Close() }()

	go func() { _, _ = io.Copy(local, remote); _ = local.Close() }()

	_, _ = io.Copy(remote, local)
}

// Shutdown asks the guest to sync and power off, and waits up to limit for it
// to confirm the sync. The caller decides how to stop a guest that doesn't.
func (s Session) Shutdown(limit time.Duration) error {
	var empty Request

	conn, err := s.Call("Shutdown", empty, limit)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	reply, err := Read(conn)
	if err != nil {
		return err
	}

	if reply.Kind != doneKind {
		return errShutdown
	}

	return nil
}
