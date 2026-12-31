// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

// Package proxyproc sets up the private descriptors and process limits of the
// workload proxy.
package proxyproc

import (
	"fmt"
	"net"
	"os"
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

// PassesServerSockets reports whether this system passes connected server sockets
// to the workload proxy.
func PassesServerSockets() bool { return true }

// SocketFile duplicates a connected socket, of the guest or of the server, without reading it.
func SocketFile(conn net.Conn) (*os.File, error) {
	if socket, ok := conn.(interface{ File() (*os.File, error) }); ok {
		return socket.File()
	}

	return nil, fmt.Errorf("export the socket: %w", os.ErrInvalid)
}
