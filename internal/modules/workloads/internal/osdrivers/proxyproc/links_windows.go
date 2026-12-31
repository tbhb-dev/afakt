// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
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

var errNoSocket = errors.New("the connection has no socket that can be duplicated")

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Links are the supervisor's two connections to the proxy, before the proxy has its ends of them.
type Links struct {
	guests net.Conn
	// The proxy's ends: of the pipe for the guest's connections, and of the control pipe.
	theirGuests, theirControl windows.Handle
}

// NewLinks makes the pipe that the guest's connections go over, and the control pipe. It returns the supervisor's end
// of the latter.
func NewLinks() (*Links, net.Conn, error) {
	guests, theirGuests, err := unnamedPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("open the pipe for the guest's connections: %w", err)
	}

	control, theirControl, err := unnamedPipe()
	if err != nil {
		return nil, nil, errors.Join(
			fmt.Errorf("open the control pipe: %w", err),
			windows.CloseHandle(guests),
			windows.CloseHandle(theirGuests),
		)
	}

	links := &Links{
		guests:      proxyinherit.Pipe(guests, "guests"),
		theirGuests: theirGuests, theirControl: theirControl,
	}

	return links, proxyinherit.Pipe(control, "proxy"), nil
}

// Attach gives cmd nothing to inherit: the proxy gets its two connections once it runs, by name of nothing.
func (*Links) Attach(*exec.Cmd) {}

// Describe moves the proxy's ends of both pipes into the running proxy. It returns what the handover has to say about
// them, and where the guest's connections go. Windows passes no sockets to the server yet, so the third connection is
// nil. Nothing is ever inheritable.
func (l *Links) Describe(proxy *os.Process) ([]byte, *Guests, net.Conn, error) {
	if l.guests == nil {
		return nil, nil, nil, errLinksUsed
	}

	var said proxyinherit.Handed

	guests, err := move(proxy, &l.theirGuests)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("give the proxy the pipe for the guest's connections: %w", err)
	}

	control, err := move(proxy, &l.theirControl)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("give the proxy the control pipe: %w", err)
	}

	said.Guests, said.Control = uint64(guests), uint64(control)

	described, err := json.Marshal(said)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("describe the proxy's pipes: %w", err)
	}

	passer := &Guests{Conn: l.guests, proxy: proxy}
	l.guests = nil

	return described, passer, nil, nil
}

// move gives the handle at held to the running proxy, and returns its value there. It closes the supervisor's one,
// also if that fails.
func move(proxy *os.Process, held *windows.Handle) (windows.Handle, error) {
	var (
		moved  windows.Handle
		failed error
	)

	err := proxy.WithHandle(func(target uintptr) {
		// This closes the supervisor's handle, also if the call fails.
		failed = windows.DuplicateHandle(
			windows.CurrentProcess(),
			*held,
			windows.Handle(target),
			&moved,
			0,
			false,
			windows.DUPLICATE_SAME_ACCESS|windows.DUPLICATE_CLOSE_SOURCE,
		)
		*held = 0
	})

	return moved, errors.Join(err, failed)
}

// Close closes what the supervisor still holds for the proxy.
func (l *Links) Close() error {
	var failed error

	for _, held := range []*windows.Handle{&l.theirGuests, &l.theirControl} {
		if *held != 0 {
			failed = errors.Join(failed, windows.CloseHandle(*held))
			*held = 0
		}
	}

	if l.guests != nil {
		failed = errors.Join(failed, l.guests.Close())
		l.guests = nil
	}

	return failed
}

// Socket is a guest's accepted connection on its way to the proxy. It stays this process's until the caller closes
// it.
type Socket struct {
	io.Closer

	handle windows.Handle // The connection's own.
}

// Export takes over conn, the guest's connection, without reading it. It closes conn if it fails.
func Export(conn net.Conn) (*Socket, error) {
	handle, err := socketOf(conn)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("export the guest's socket: %w", err), conn.Close())
	}

	return &Socket{Closer: conn, handle: handle}, nil
}

// Guests is the supervisor's end of the pipe that the guest's connections go to the proxy over.
type Guests struct {
	net.Conn

	proxy *os.Process
}

// Pass makes a copy of socket for the proxy, sends what opens it, and returns once the proxy has opened it. Only then
// may the caller close its own socket.
func (g *Guests) Pass(socket *Socket) error {
	var (
		copied windows.WSAProtocolInfo
		failed error
	)

	// The open handle keeps the proxy's ID from going to another process meanwhile.
	err := g.proxy.WithHandle(func(uintptr) {
		failed = windows.WSADuplicateSocket(socket.handle, uint32(g.proxy.Pid), &copied)
	})

	err = errors.Join(err, failed)
	if err != nil {
		return fmt.Errorf("give the proxy the guest's socket: %w", err)
	}

	err = binary.Write(g.Conn, binary.LittleEndian, &copied)
	if err != nil {
		return fmt.Errorf("pass a socket: %w", err)
	}

	// The proxy's receipt. It ends with an error if the proxy closes its end, or at a deadline of g.
	_, err = io.ReadFull(g.Conn, make([]byte, 1))
	if err != nil {
		return fmt.Errorf("wait for the receipt of a passed socket: %w", err)
	}

	return nil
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
