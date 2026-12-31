// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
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
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const pipeBuffer = 64 << 10

var errNoSocket = errors.New("the connection has no socket that can be duplicated")

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Links are the supervisor's connections to the proxy, before the proxy has its ends of them.
type Links struct {
	guests, servers *sockets.Channel
	// The proxy's ends: of the pipe for the guest's connections, of the control pipe, and of the pipe for those to the
	// server.
	theirGuests, theirControl, theirServers windows.Handle
}

// NewLinks makes the pipe that the guest's connections go over, the control pipe, and the pipe that connections to the
// server go over. It returns the supervisor's end of the control pipe, which the caller closes.
func NewLinks() (*Links, net.Conn, error) {
	var (
		ours   [3]*sockets.Channel
		theirs [3]windows.Handle
		err    error
	)

	for i, name := range [...]string{"proxy guests", "proxy", "proxy servers"} {
		ours[i], theirs[i], err = pipePair(name)
		if err != nil {
			for j := range i {
				err = errors.Join(err, ours[j].Close(), windows.CloseHandle(theirs[j]))
			}

			return nil, nil, fmt.Errorf("open the pipe %q: %w", name, err)
		}
	}

	links := &Links{
		guests: ours[0], servers: ours[2],
		theirGuests: theirs[0], theirControl: theirs[1], theirServers: theirs[2],
	}

	return links, ours[1], nil
}

// SocketPair returns the supervisor's end of a pipe without a name, over which sockets pass, and the other end.
func SocketPair() (net.Conn, *os.File, error) {
	ours, theirs, err := pipePair("proxy")
	if err != nil {
		return nil, nil, err
	}

	return ours, os.NewFile(uintptr(theirs), "proxy's end"), nil
}

func pipePair(name string) (*sockets.Channel, windows.Handle, error) {
	ours, theirs, err := unnamedPipe()
	if err != nil {
		return nil, 0, err
	}

	return sockets.NewChannel(ours, name), theirs, nil
}

// Attach gives cmd nothing to inherit: the proxy gets its connections once it runs, by name of nothing.
func (*Links) Attach(*exec.Cmd) {}

// Describe moves the proxy's ends of the pipes into the running proxy. It returns what the handover has to say about
// them, where the guest's connections go, and where connections to the server go. Only from then on does sockets.Pass
// make copies for that proxy. Nothing is ever inheritable.
func (l *Links) Describe(proxy *os.Process) ([]byte, *Guests, net.Conn, error) {
	if l.guests == nil {
		return nil, nil, nil, errLinksUsed
	}

	var said proxyinherit.Handed

	guests, err := move(proxy, &l.theirGuests)
	if err != nil {
		return nil, nil, nil, fmt.Errorf(
			"give the proxy the pipe for the guest's connections: %w",
			err,
		)
	}

	control, err := move(proxy, &l.theirControl)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("give the proxy the control pipe: %w", err)
	}

	servers, err := move(proxy, &l.theirServers)
	if err != nil {
		return nil, nil, nil, fmt.Errorf(
			"give the proxy the pipe for the server's connections: %w",
			err,
		)
	}

	said.Guests, said.Control, said.Servers = uint64(guests), uint64(control), uint64(servers)

	described, err := json.Marshal(said)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("describe the proxy's pipes: %w", err)
	}

	l.guests.To(proxy)
	l.servers.To(proxy)

	passer, serverPipe := &Guests{Conn: l.guests}, l.servers
	l.guests, l.servers = nil, nil

	return described, passer, serverPipe, nil
}

// move gives the handle at held to the running proxy, and returns its value there. It closes the supervisor's one,
// also if that fails.
func move(proxy *os.Process, held *windows.Handle) (windows.Handle, error) {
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
		failed = windows.DuplicateHandle(windows.CurrentProcess(), *held, target, &moved,
			0, false, windows.DUPLICATE_SAME_ACCESS|windows.DUPLICATE_CLOSE_SOURCE)
		*held = 0
	})

	return moved, errors.Join(err, failed)
}

// Close closes what the supervisor still holds for the proxy.
func (l *Links) Close() error {
	var failed error

	for _, held := range []*windows.Handle{&l.theirGuests, &l.theirControl, &l.theirServers} {
		if *held != 0 {
			failed = errors.Join(failed, windows.CloseHandle(*held))
			*held = 0
		}
	}

	if l.guests != nil {
		failed = errors.Join(failed, l.guests.Close())
		l.guests = nil
	}

	if l.servers != nil {
		failed = errors.Join(failed, l.servers.Close())
		l.servers = nil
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
type Guests struct{ net.Conn }

// Pass sends socket to the proxy, and returns once the proxy has it. Only then may the caller close its own.
func (g *Guests) Pass(socket *Socket) error { return sockets.PassHandle(g.Conn, socket.handle) }

// SocketFile duplicates a connected socket, such as a TCP connection to the server, without reading it. The caller
// closes the copy, which no child inherits. The connection stays the caller's.
func SocketFile(conn net.Conn) (*os.File, error) {
	if socket, ok := conn.(interface{ File() (*os.File, error) }); ok {
		return socket.File()
	}

	return nil, fmt.Errorf("export the socket: %w", os.ErrInvalid)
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
