// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"reflect"
	"syscall"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyinherit"
)

const pipeBuffer = 64 << 10

var (
	errNoSocket  = errors.New("the connection has no socket that can be duplicated")
	errLinksUsed = errors.New("the links were handed over or closed")
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Links are the guest's connection and the proxy's end of the control pipe, before the proxy has them.
type Links struct {
	socket, control windows.Handle
}

// NewLinks takes the accepted guest connection, unread, and makes the control pipe. It returns the supervisor's end
// of that. The caller keeps guest open until the proxy has said that it's ready, and then closes it.
func NewLinks(guest net.Conn) (*Links, net.Conn, error) {
	socket, err := socketOf(guest)
	if err != nil {
		return nil, nil, fmt.Errorf("export the guest's socket: %w", err)
	}

	server, client, err := unnamedPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("open the control pipe: %w", err)
	}

	return &Links{socket: socket, control: client}, proxyinherit.Pipe(server, "proxy"), nil
}

// Attach gives cmd nothing to inherit: the proxy gets its two connections once it runs, by name of nothing.
func (*Links) Attach(*exec.Cmd) {}

// Describe moves the control pipe's end into the running proxy, makes a copy of the guest's socket for it, and
// returns what the handover has to say about both. Nothing is ever inheritable.
func (l *Links) Describe(proxy *os.Process) ([]byte, error) {
	if l.control == 0 {
		return nil, errLinksUsed
	}

	var (
		moved  windows.Handle
		failed error
	)

	err := proxy.WithHandle(func(target uintptr) {
		// This closes the supervisor's handle, also if the call fails.
		failed = windows.DuplicateHandle(
			windows.CurrentProcess(),
			l.control,
			windows.Handle(target),
			&moved,
			0,
			false,
			windows.DUPLICATE_SAME_ACCESS|windows.DUPLICATE_CLOSE_SOURCE,
		)
		l.control = 0
	})

	err = errors.Join(err, failed)
	if err != nil {
		return nil, fmt.Errorf("give the proxy the control pipe: %w", err)
	}

	said := proxyinherit.Handed{Control: uint64(moved), Guest: windows.WSAProtocolInfo{}}

	err = windows.WSADuplicateSocket(l.socket, uint32(proxy.Pid), &said.Guest)
	if err != nil {
		return nil, fmt.Errorf("give the proxy the guest's socket: %w", err)
	}

	return json.Marshal(said)
}

// Close closes what the supervisor still holds for the proxy.
func (l *Links) Close() error {
	if l.control == 0 {
		return nil
	}

	err := windows.CloseHandle(l.control)
	l.control = 0

	return errors.Join(err)
}

// socketOf returns the socket of conn, which stays conn's.
func socketOf(conn net.Conn) (windows.Handle, error) {
	var socket windows.Handle

	switch conn := conn.(type) {
	case *winio.HvsockConn:
		// go-winio keeps the socket to itself and has no way to duplicate it.
		file := reflect.ValueOf(conn).Elem().FieldByName("sock")
		if file.Kind() != reflect.Pointer || file.IsNil() {
			return 0, errNoSocket
		}

		handle := file.Elem().FieldByName("handle")
		if handle.Kind() != reflect.Uintptr {
			return 0, errNoSocket
		}

		return windows.Handle(handle.Uint()), nil
	case syscall.Conn:
		raw, err := conn.SyscallConn()
		if err == nil {
			err = raw.Control(func(fd uintptr) { socket = windows.Handle(fd) })
		}

		return socket, errors.Join(err)
	default:
		return 0, errNoSocket
	}
}

// unnamedPipe makes a pipe that has no name, so no program can open it, as Windows' own anonymous pipes. Unlike
// those, both ends read and write, and take overlapped I/O.
func unnamedPipe() (windows.Handle, windows.Handle, error) {
	const (
		access = windows.SYNCHRONIZE | windows.GENERIC_READ | windows.GENERIC_WRITE
		share  = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE
	)

	var (
		root, server, client windows.Handle
		status               windows.IO_STATUS_BLOCK
	)

	device, err := windows.NewNTUnicodeString(`\Device\NamedPipe\`)
	if err != nil {
		return 0, 0, errors.Join(err)
	}

	err = windows.NtCreateFile(
		&root,
		windows.SYNCHRONIZE|windows.GENERIC_READ,
		attributes(0, device),
		&status,
		nil,
		0,
		share,
		windows.FILE_OPEN,
		windows.FILE_SYNCHRONOUS_IO_NONALERT,
		0,
		0,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("open the pipe device: %w", err)
	}

	defer func() { _ = windows.CloseHandle(root) }()

	var unnamed windows.NTUnicodeString

	wait := int64(-1) // In units of 100 ns. No client ever waits for this pipe.

	err = windows.NtCreateNamedPipeFile(
		&server,
		access,
		attributes(root, &unnamed),
		&status,
		share,
		windows.FILE_CREATE,
		0,
		windows.FILE_PIPE_BYTE_STREAM_TYPE,
		windows.FILE_PIPE_BYTE_STREAM_MODE,
		windows.FILE_PIPE_QUEUE_OPERATION,
		1,
		pipeBuffer,
		pipeBuffer,
		&wait,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("make the pipe: %w", err)
	}

	err = windows.NtCreateFile(&client, access, attributes(server, &unnamed), &status,
		nil, 0, share, windows.FILE_OPEN, 0, 0, 0)
	if err != nil {
		return 0, 0, errors.Join(
			fmt.Errorf("open the pipe's other end: %w", err),
			windows.CloseHandle(server),
		)
	}

	return server, client, nil
}

// attributes names what to open, below root. No child inherits the handle.
func attributes(root windows.Handle, name *windows.NTUnicodeString) *windows.OBJECT_ATTRIBUTES {
	return &windows.OBJECT_ATTRIBUTES{
		Length:             uint32(reflect.TypeFor[windows.OBJECT_ATTRIBUTES]().Size()),
		RootDirectory:      root,
		ObjectName:         name,
		Attributes:         windows.OBJ_CASE_INSENSITIVE,
		SecurityDescriptor: nil,
		SecurityQoS:        nil,
	}
}
