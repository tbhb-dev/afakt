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
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const pipeBuffer = 64 << 10

var (
	errNoSocket  = errors.New("the connection has no socket that can be duplicated")
	errLinksUsed = errors.New("the links were handed over or closed")
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Links are the proxy's ends of its two pipes, before the proxy has them.
type Links struct {
	guests, control windows.Handle
	passing         *sockets.Channel // The supervisor's end of the pipe for the guest's connections.
}

// NewLinks makes the proxy's two pipes, and returns the supervisor's ends: what the guest's connections go over, and
// the control connection.
func NewLinks() (*Links, net.Conn, net.Conn, error) {
	passing, guests, err := unnamedPipe()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open the pipe for the guest's connections: %w", err)
	}

	server, control, err := unnamedPipe()
	if err != nil {
		return nil, nil, nil, errors.Join(fmt.Errorf("open the control pipe: %w", err),
			windows.CloseHandle(passing), windows.CloseHandle(guests))
	}

	links := &Links{
		guests:  guests,
		control: control,
		passing: sockets.NewChannel(passing, "proxy guests"),
	}

	return links, links.passing, sockets.NewChannel(server, "proxy"), nil
}

// Attach gives cmd nothing to inherit: the proxy gets its pipes once it runs, by name of nothing.
func (*Links) Attach(*exec.Cmd) {}

// Describe moves the pipes' ends into the running proxy, and returns what the handover has to say about them. Only
// then does sockets.Pass make copies for that proxy. Nothing is ever inheritable.
func (l *Links) Describe(proxy *os.Process) ([]byte, error) {
	var said proxyinherit.Handed

	for _, end := range []struct {
		handle *windows.Handle
		moved  *uint64
	}{{&l.guests, &said.Guests}, {&l.control, &said.Control}} {
		moved, err := move(end.handle, proxy)
		if err != nil {
			return nil, fmt.Errorf("give the proxy its pipes: %w", err)
		}

		*end.moved = uint64(moved)
	}

	l.passing.To(proxy.Pid)

	return json.Marshal(said)
}

// move takes handle out of this process, and returns it as the proxy has it.
func move(handle *windows.Handle, proxy *os.Process) (windows.Handle, error) {
	if *handle == 0 {
		return 0, errLinksUsed
	}

	var (
		moved  windows.Handle
		failed error
	)

	err := proxy.WithHandle(func(known uintptr) {
		var target windows.Handle

		// A handle of os.FindProcess lacks the right to take handles, so this asks for it.
		failed = windows.DuplicateHandle(
			windows.CurrentProcess(),
			windows.Handle(known),
			windows.CurrentProcess(),
			&target,
			windows.PROCESS_DUP_HANDLE,
			false,
			0,
		)
		if failed != nil {
			return
		}

		defer func() { _ = windows.CloseHandle(target) }()

		// This closes the supervisor's handle, also if the call fails.
		failed = windows.DuplicateHandle(windows.CurrentProcess(), *handle, target, &moved,
			0, false, windows.DUPLICATE_SAME_ACCESS|windows.DUPLICATE_CLOSE_SOURCE)
		*handle = 0
	})

	return moved, errors.Join(err, failed)
}

// Close closes what the supervisor still holds for the proxy.
func (l *Links) Close() error {
	var failed error

	for _, handle := range []*windows.Handle{&l.guests, &l.control} {
		if *handle != 0 {
			failed = errors.Join(failed, windows.CloseHandle(*handle))
			*handle = 0
		}
	}

	return failed
}

// GuestFile duplicates the accepted guest socket without reading it. [sockets.Pass] takes it, and the caller closes
// it. The connection stays the caller's.
func GuestFile(conn net.Conn) (*os.File, error) {
	socket, err := socketOf(conn)
	if err != nil {
		return nil, fmt.Errorf("export the guest's socket: %w", err)
	}

	var copied windows.Handle

	err = windows.DuplicateHandle(
		windows.CurrentProcess(),
		socket,
		windows.CurrentProcess(),
		&copied,
		0,
		false,
		windows.DUPLICATE_SAME_ACCESS,
	)
	if err != nil {
		return nil, fmt.Errorf("export the guest's socket: %w", err)
	}

	return os.NewFile(uintptr(copied), "guest"), nil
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
