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
)

// DisableCoreDumps prevents the supervisor and its children from dumping secrets.
func DisableCoreDumps() error {
	err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0})
	if err != nil {
		return fmt.Errorf("set the core dump limit: %w", err)
	}

	return nil
}

// Links are the supervisor's copies of the two descriptors that the proxy inherits.
type Links struct{ files []*os.File }

// NewLinks duplicates the accepted guest socket without reading it, and makes the control connection. It returns the
// supervisor's end of that. The caller still closes guest.
func NewLinks(guest net.Conn) (*Links, net.Conn, error) {
	socket, ok := guest.(interface{ File() (*os.File, error) })
	if !ok {
		return nil, nil, fmt.Errorf("export the guest's socket: %w", os.ErrInvalid)
	}

	file, err := socket.File()
	if err != nil {
		return nil, nil, fmt.Errorf("export the guest's socket: %w", err)
	}

	control, child, err := socketPair()
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}

	// The order gives the descriptors of package handover: the guest, then the control socket.
	return &Links{files: []*os.File{file, child}}, control, nil
}

// Attach gives cmd what the proxy inherits. Call it before the start.
func (l *Links) Attach(cmd *exec.Cmd) { cmd.ExtraFiles = l.files }

// Describe returns what the handover has to say about the links, which is nothing here. Call it once the proxy runs.
// It closes the supervisor's copies: the guest's socket belongs to the proxy, and the peer of the control connection
// must see the proxy's death.
func (l *Links) Describe(*os.Process) ([]byte, error) { return nil, l.Close() }

// Close closes what the supervisor still holds for the proxy.
func (l *Links) Close() error {
	var failed error

	for _, file := range l.files {
		failed = errors.Join(failed, file.Close())
	}

	l.files = nil

	return failed
}

// socketPair returns the supervisor's connection and the descriptor for the proxy.
func socketPair() (net.Conn, *os.File, error) {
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

// Limit is what bounds a started proxy, which nothing does here yet.
type Limit struct{}

// LimitMemory limits nothing here.
func LimitMemory(*os.Process) (*Limit, error) { return new(Limit), nil }

// Close reports that the proxy didn't go over a limit, as it has none here.
func (*Limit) Close() (bool, error) { return false, nil }
