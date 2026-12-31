// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyinherit

import (
	"encoding/binary"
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

// Handed is what the handover says about the proxy's two connections: the handles of its ends of two pipes, in the
// proxy's process.
type Handed struct {
	// Guests is the pipe that the guest's connections come over.
	Guests uint64 `json:"guests"`
	// Control is the supervisor's pipe.
	Control uint64 `json:"control"`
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

// Inherit opens the guest's connections and the supervisor's pipe in the proxy, from what the handover says. Windows
// passes no sockets to the server yet, so the third connection is nil.
func Inherit(described []byte) (net.Listener, net.Conn, net.Listener, error) {
	var said Handed

	if len(described) == 0 || json.Unmarshal(described, &said) != nil || said.Guests == 0 ||
		said.Control == 0 {
		return nil, nil, nil, fmt.Errorf("the guest's connections: %w", errNoLinks)
	}

	guests := Pipe(windows.Handle(said.Guests), "guests")
	control := Pipe(windows.Handle(said.Control), "supervisor")

	var data windows.WSAData

	err := windows.WSAStartup(winsockVersion, &data)
	if err != nil {
		return nil, nil, nil, errors.Join(
			fmt.Errorf("the guest's connections: %w", err), guests.Close(), control.Close(),
		)
	}

	return passed{guests}, control, nil, nil
}

// passed are the guest's connections that the supervisor sends over its pipe.
type passed struct{ pipe net.Conn }

func (p passed) Close() error { return errors.Join(p.pipe.Close()) }
func (passed) Addr() net.Addr { return address("guests") }

// Accept receives the next connection. It returns an [io.EOF] once no more come.
func (p passed) Accept() (net.Conn, error) {
	var copied windows.WSAProtocolInfo

	err := binary.Read(p.pipe, binary.LittleEndian, &copied)
	if err != nil {
		return nil, fmt.Errorf("receive a passed socket: %w", err)
	}

	handle, err := windows.WSASocket(fromInfo, fromInfo, fromInfo, &copied, 0,
		windows.WSA_FLAG_OVERLAPPED|noInherit)
	if err != nil {
		return nil, fmt.Errorf("open a passed socket: %w", err)
	}

	// The receipt, for which the sender waits. A sender that's gone needs none.
	_, _ = p.pipe.Write([]byte{0})

	guest, err := newSocket(handle)
	if err != nil {
		return nil, fmt.Errorf("open a passed socket: %w", err)
	}

	return guest, nil
}

// pipe is one end of the control pipe as a connection. Go's files do overlapped I/O with deadlines.
type pipe struct{ *os.File }

// Pipe takes over handle, one end of the control pipe, as a connection.
func Pipe(handle windows.Handle, name string) net.Conn {
	return pipe{File: os.NewFile(uintptr(handle), name)}
}

func (pipe) LocalAddr() net.Addr  { return address("control pipe") }
func (pipe) RemoteAddr() net.Addr { return address("control pipe") }
