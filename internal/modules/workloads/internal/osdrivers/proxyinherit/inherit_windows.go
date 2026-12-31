// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyinherit

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// The flags of WerSetFlags, from werapi.h.
const (
	werNoHeap = 0x1  // WER_FAULT_REPORTING_FLAG_NOHEAP
	werNoUI   = 0x20 // WER_FAULT_REPORTING_NO_UI, which Go's runtime sets at its start.
)

var (
	errNoLinks = errors.New("the handover doesn't say where they are")
	errWER     = errors.New("Windows Error Reporting refused the flags")
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

var werSetFlags = windows.NewLazySystemDLL("kernel32.dll").NewProc("WerSetFlags")

// Handed is what the handover says about the proxy's three pipes, as handles in the proxy's process.
type Handed struct {
	// Guests is the end of the pipe that the guest's connections come over.
	Guests uint64 `json:"guests"`
	// Control is the end of the pipe to the supervisor.
	Control uint64 `json:"control"`
	// Servers is the end of the pipe that the sockets connected to the server come over.
	Servers uint64 `json:"servers"`
}

// DisableCoreDumps tells Windows Error Reporting to leave this process's heap out of a report. It does nothing
// against a program of the same account or an administrator that writes a dump itself, and each process calls it
// for itself.
func DisableCoreDumps() error {
	result, _, _ := werSetFlags.Call(werNoHeap | werNoUI)
	if result != 0 {
		return fmt.Errorf("%w: HRESULT %#x", errWER, result)
	}

	return nil
}

// Inherit opens what gives the guest's connections, what gives those to the server, and the supervisor's pipe in the
// proxy, from what the handover says.
func Inherit(described []byte) (net.Listener, net.Listener, net.Conn, error) {
	var said Handed

	if len(described) == 0 || json.Unmarshal(described, &said) != nil || said.Guests == 0 ||
		said.Control == 0 || said.Servers == 0 {
		return nil, nil, nil, fmt.Errorf("the guest's connections: %w", errNoLinks)
	}

	control := sockets.NewChannel(windows.Handle(said.Control), "supervisor")

	guests, err := passed(said.Guests, "guests")
	if err != nil {
		return nil, nil, nil, errors.Join(
			fmt.Errorf("the guest's connections: %w", err), control.Close(),
		)
	}

	servers, err := passed(said.Servers, "servers")
	if err != nil {
		return nil, nil, nil, errors.Join(
			fmt.Errorf("the server's connections: %w", err), guests.Close(), control.Close(),
		)
	}

	return guests, servers, control, nil
}

// passed returns the connections that the supervisor passes on over the pipe at handle.
func passed(handle uint64, name string) (net.Listener, error) {
	from := sockets.NewChannel(windows.Handle(handle), name)

	connections, err := sockets.Passed(from)
	if err != nil {
		return nil, errors.Join(err, from.Close())
	}

	return connections, nil
}
