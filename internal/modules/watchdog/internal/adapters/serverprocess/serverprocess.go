// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverprocess asks the server on this computer whether it works, and the system
// about the server's process.
package serverprocess

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// The server has this long to answer /healthz, with at most this many bytes.
const timeout, maxAnswer = 5 * time.Second, 4 << 10

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

// Server is the server at an address.
type Server struct{ address netip.AddrPort }

// New returns the server at the address.
func New(address netip.AddrPort) Server { return Server{address} }

// Ask returns the ID of the process that answers for the server, or 0, and whether the
// server's port is closed. The port of a server that hangs is still open, because the
// system takes its connections. With too many of them, it resets new ones.
//
//nolint:forbidigo // A probe with a limit of 5 seconds. Silence is what it looks for.
func (s Server) Ask(ctx context.Context) (int, bool) {
	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	client := http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+s.address.String()+"/healthz", nil)
	if err != nil {
		return 0, false
	}

	response, err := client.Do(request)
	if err != nil {
		return 0, errors.Is(err, syscall.ECONNREFUSED)
	}
	defer func() { _ = response.Body.Close() }()

	// A newer server can send more fields, and it doesn't hang.
	var answer struct {
		PID int `json:"pid"`
	}

	err = json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer)
	if err != nil || response.StatusCode != http.StatusOK {
		return 0, false
	}

	return max(answer.PID, 0), false
}

// Identity tells a running process apart from a later one with the same ID.
func (Server) Identity(ctx context.Context, pid int) (string, error) {
	identity, err := process.Identity(ctx, pid)

	return identity, errors.Join(err)
}

// Paused reports whether a signal or a debugger has stopped the process.
func (Server) Paused(ctx context.Context, pid int) bool { return process.Paused(ctx, pid) }
