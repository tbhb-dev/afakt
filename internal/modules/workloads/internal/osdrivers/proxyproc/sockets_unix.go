// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

// Package proxyproc sets up the private descriptors and process limits of the
// workload proxy.
package proxyproc

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// descriptorBytes is the size of one descriptor in a control message.
const descriptorBytes = 4

// DisableCoreDumps prevents the supervisor and its children from dumping secrets.
func DisableCoreDumps() error {
	err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0})
	if err != nil {
		return fmt.Errorf("set the core dump limit: %w", err)
	}

	return nil
}

// SocketPair returns the supervisor's connection and the descriptor for the proxy.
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
	if err != nil {
		_ = child.Close()

		return nil, nil, fmt.Errorf("open the supervisor's control connection: %w", err)
	}

	return conn, child, nil
}

// GuestFile duplicates the accepted guest socket without reading it.
func GuestFile(conn net.Conn) (*os.File, error) {
	if socket, ok := conn.(interface{ File() (*os.File, error) }); ok {
		return socket.File()
	}

	return nil, fmt.Errorf("export the guest's socket: %w", os.ErrInvalid)
}

// SendGuest passes the descriptor of a connection of the guest over to, which is the supervisor's end of a
// [SocketPair]. Nothing reads that end, so no descriptor can come back on it.
func SendGuest(to net.Conn, guest *os.File) error {
	socket, ok := to.(*net.UnixConn)
	if !ok {
		return fmt.Errorf("pass the guest's socket: %w", os.ErrInvalid)
	}

	// A stream carries a descriptor only along with a byte.
	_, _, err := socket.WriteMsgUnix([]byte{0}, unix.UnixRights(int(guest.Fd())), nil)
	if err != nil {
		return fmt.Errorf("pass the guest's socket: %w", err)
	}

	return nil
}

// Guests returns the connections that [SendGuest] passes over from, one for each Accept, until the sender closes its
// end. Closing the listener closes from.
func Guests(from net.Conn) (net.Listener, error) {
	socket, ok := from.(*net.UnixConn)
	if !ok {
		return nil, fmt.Errorf("receive the guest's sockets: %w", os.ErrInvalid)
	}

	return guests{socket}, nil
}

type guests struct{ socket *net.UnixConn }

func (g guests) Close() error   { return g.socket.Close() }
func (g guests) Addr() net.Addr { return g.socket.LocalAddr() }

// Accept receives the next connection. It returns [io.EOF] once no more come.
func (g guests) Accept() (net.Conn, error) {
	// Room for one descriptor. The system closes what doesn't fit.
	control := make([]byte, unix.CmsgSpace(descriptorBytes))

	read, received, _, _, err := g.socket.ReadMsgUnix(make([]byte, 1), control)
	if err != nil {
		return nil, fmt.Errorf("receive the guest's socket: %w", err)
	}

	if read == 0 {
		return nil, io.EOF
	}

	descriptors, err := rights(control[:received])
	if err != nil || len(descriptors) != 1 {
		for _, descriptor := range descriptors {
			_ = unix.Close(descriptor)
		}

		return nil, fmt.Errorf("receive the guest's socket: %w", errors.Join(os.ErrInvalid, err))
	}

	unix.CloseOnExec(descriptors[0])

	file := os.NewFile(uintptr(descriptors[0]), "guest")
	defer func() { _ = file.Close() }() // The connection has a copy.

	conn, err := net.FileConn(file)
	if err != nil {
		return nil, fmt.Errorf("open the guest's socket: %w", err)
	}

	return conn, nil
}

// rights are the descriptors in the control messages of one receive.
func rights(control []byte) ([]int, error) {
	messages, err := unix.ParseSocketControlMessage(control)
	if err != nil {
		return nil, err
	}

	var descriptors []int

	for _, message := range messages {
		passed, err := unix.ParseUnixRights(&message)
		if err != nil {
			return descriptors, err
		}

		descriptors = append(descriptors, passed...)
	}

	return descriptors, nil
}
