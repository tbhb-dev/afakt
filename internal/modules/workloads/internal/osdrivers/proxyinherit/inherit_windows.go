// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyinherit

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	winsockVersion = 0x202
	fromInfo       = -1   // FROM_PROTOCOL_INFO
	noInherit      = 0x80 // WSA_FLAG_NO_HANDLE_INHERIT
)

// The flags of WerSetFlags, from werapi.h.
const (
	werNoHeap = 0x1  // WER_FAULT_REPORTING_FLAG_NOHEAP
	werNoUI   = 0x20 // WER_FAULT_REPORTING_NO_UI, which Go's runtime sets at its start.
)

var (
	errNoLinks = errors.New("the handover doesn't say where it is")
	errWER     = errors.New("Windows Error Reporting refused the flags")
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

var werSetFlags = windows.NewLazySystemDLL("kernel32.dll").NewProc("WerSetFlags")

// Handed is what the handover says about the proxy's two connections.
type Handed struct {
	// Control is the handle of the pipe's end, in the proxy's process.
	Control uint64 `json:"control"`
	// Guest describes the copy of the guest's socket that Windows keeps for the proxy.
	Guest windows.WSAProtocolInfo `json:"guest"`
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

// Inherit opens the guest's connection and the supervisor's pipe in the proxy, from what the handover says. It also
// keeps the proxy's heap out of error reports, which the supervisor can't do for it.
func Inherit(described []byte) (net.Conn, net.Conn, error) {
	err := DisableCoreDumps()
	if err != nil {
		return nil, nil, err
	}

	var said Handed

	if len(described) == 0 || json.Unmarshal(described, &said) != nil || said.Control == 0 {
		return nil, nil, fmt.Errorf("the guest's connection: %w", errNoLinks)
	}

	control := Pipe(windows.Handle(said.Control), "supervisor")

	var data windows.WSAData

	err = windows.WSAStartup(winsockVersion, &data)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the guest's connection: %w", err), control.Close())
	}

	handle, err := windows.WSASocket(fromInfo, fromInfo, fromInfo, &said.Guest, 0,
		windows.WSA_FLAG_OVERLAPPED|noInherit)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the guest's connection: %w", err), control.Close())
	}

	guest, err := newSocket(handle)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("the guest's connection: %w", err), control.Close())
	}

	return guest, control, nil
}

// pipe is one end of the control pipe as a connection. Go's files do overlapped I/O with deadlines.
type pipe struct{ *os.File }

// Pipe takes over handle, one end of the control pipe, as a connection.
func Pipe(handle windows.Handle, name string) net.Conn {
	return pipe{File: os.NewFile(uintptr(handle), name)}
}

func (pipe) LocalAddr() net.Addr  { return address("control pipe") }
func (pipe) RemoteAddr() net.Addr { return address("control pipe") }
