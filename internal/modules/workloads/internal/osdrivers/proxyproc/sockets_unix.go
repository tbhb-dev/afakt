// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// DisableCoreDumps prevents the supervisor and its children from dumping secrets.
func DisableCoreDumps() error {
	err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0})
	if err != nil {
		return fmt.Errorf("set the core dump limit: %w", err)
	}

	return nil
}

// Links are the supervisor's two connections to the proxy, before the proxy runs.
type Links struct {
	guests net.Conn
	files  []*os.File // The proxy's ends.
}

// NewLinks makes the socket that the guest's connections go over, and the control connection. It returns the
// supervisor's end of the latter.
func NewLinks() (*Links, net.Conn, error) {
	guests, guestsChild, err := SocketPair()
	if err != nil {
		return nil, nil, err
	}

	control, controlChild, err := SocketPair()
	if err != nil {
		return nil, nil, errors.Join(err, guests.Close(), guestsChild.Close())
	}

	// Package proxyinherit reads them in this order: the guest's connections, then the control socket.
	return &Links{guests: guests, files: []*os.File{guestsChild, controlChild}}, control, nil
}

// Attach gives cmd what the proxy inherits. Call it before the start.
func (l *Links) Attach(cmd *exec.Cmd) { cmd.ExtraFiles = l.files }

// Describe returns what the handover has to say about the links, which is nothing here, and where the guest's
// connections go. Call it once the proxy runs. It closes the supervisor's copies of the proxy's ends, so that the
// peer of each connection sees the proxy's death.
func (l *Links) Describe(*os.Process) ([]byte, *Guests, error) {
	if l.guests == nil {
		return nil, nil, errLinksUsed
	}

	err := l.closeFiles()
	if err != nil {
		return nil, nil, err
	}

	guests := &Guests{Conn: l.guests}
	l.guests = nil

	return nil, guests, nil
}

// Close closes what the supervisor still holds for the proxy.
func (l *Links) Close() error {
	failed := l.closeFiles()

	if l.guests != nil {
		failed = errors.Join(failed, l.guests.Close())
		l.guests = nil
	}

	return failed
}

func (l *Links) closeFiles() error {
	var failed error

	for _, file := range l.files {
		failed = errors.Join(failed, file.Close())
	}

	l.files = nil

	return failed
}

// Socket is a guest's accepted connection on its way to the proxy. The caller closes it.
type Socket struct{ *os.File }

// Export takes over conn, the guest's connection, without reading it. It closes conn, also when it fails.
func Export(conn net.Conn) (*Socket, error) {
	defer func() { _ = conn.Close() }() // The file is a copy.

	socket, ok := conn.(interface{ File() (*os.File, error) })
	if !ok {
		return nil, fmt.Errorf("export the guest's socket: %w", os.ErrInvalid)
	}

	file, err := socket.File()
	if err != nil {
		return nil, fmt.Errorf("export the guest's socket: %w", err)
	}

	return &Socket{File: file}, nil
}

// Guests is the supervisor's end of the socket that the guest's connections go to the proxy over.
type Guests struct{ net.Conn }

// Pass sends socket to the proxy, and returns once the proxy has it.
func (g *Guests) Pass(socket *Socket) error { return sockets.Pass(g.Conn, socket.File) }

// SocketPair returns the supervisor's connection and the descriptor for the proxy. A descriptor that the proxy sends
// over them doesn't stay open in the supervisor.
func SocketPair() (net.Conn, *os.File, error) {
	// Darwin's socketpair can't set close-on-exec atomically. Exclude fork until
	// both descriptors are closed on exec.
	syscall.ForkLock.RLock()

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err == nil {
		unix.CloseOnExec(fds[0])
		unix.CloseOnExec(fds[1])
	}

	syscall.ForkLock.RUnlock()

	if err != nil {
		return nil, nil, fmt.Errorf("open the control socket pair: %w", err)
	}

	parent := os.NewFile(uintptr(fds[0]), "supervisor")
	child := os.NewFile(uintptr(fds[1]), "proxy")

	defer func() { _ = parent.Close() }()

	conn, err := net.FileConn(parent)
	if err == nil {
		conn, err = sockets.WithoutDescriptors(conn)
	}

	if err != nil {
		_ = child.Close()

		return nil, nil, fmt.Errorf("open the supervisor's control connection: %w", err)
	}

	return conn, child, nil
}

// SocketFile duplicates a connected socket, of the guest or of the server, without reading it.
func SocketFile(conn net.Conn) (*os.File, error) {
	if socket, ok := conn.(interface{ File() (*os.File, error) }); ok {
		return socket.File()
	}

	return nil, fmt.Errorf("export the socket: %w", os.ErrInvalid)
}

// Limit is what bounds a started proxy, which nothing does here yet.
type Limit struct{}

// LimitMemory limits nothing here.
func LimitMemory(*os.Process) (*Limit, error) { return new(Limit), nil }

// Close reports that the proxy didn't go over a limit, as it has none here.
func (*Limit) Close() (bool, error) { return false, nil }
