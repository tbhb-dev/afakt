// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc

import (
	"context"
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

// NewLinks makes the proxy's two connections, and returns the supervisor's ends: what the guest's connections go
// over, and the control connection.
func NewLinks() (*Links, net.Conn, net.Conn, error) {
	guests, guestsChild, err := socketPair()
	if err != nil {
		return nil, nil, nil, err
	}

	control, controlChild, err := socketPair()
	if err != nil {
		return nil, nil, nil, errors.Join(err, guests.Close(), guestsChild.Close())
	}

	// Package proxyinherit reads them in this order: the guests, then the control socket.
	return &Links{files: []*os.File{guestsChild, controlChild}}, guests, control, nil
}

// Attach gives cmd what the proxy inherits. Call it before the start.
func (l *Links) Attach(cmd *exec.Cmd) { cmd.ExtraFiles = l.files }

// Describe returns what the handover has to say about the links, which is nothing here. Call it once the proxy runs.
// It closes the supervisor's copies: the peer of the control connection must see the proxy's death.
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

// Start starts the proxy, which ctx's end kills.
func Start(ctx context.Context, command Command) (*Proxy, error) {
	cmd := program(ctx, command.Path)
	cmd.Env = []string{}
	cmd.Stdin, cmd.Stderr = command.Input, command.Log
	command.Links.Attach(cmd)
	KillWithParent(cmd)

	err := cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start the workload proxy: %w", err)
	}

	return &Proxy{Process: cmd.Process, wait: func() { _ = cmd.Wait() }}, nil
}

// program is the command that runs the proxy's program at path, which the supervisor's caller names.
func program(ctx context.Context, path string) *exec.Cmd { return exec.CommandContext(ctx, path) }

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

// GuestFile duplicates the accepted guest socket without reading it.
func GuestFile(conn net.Conn) (*os.File, error) {
	if socket, ok := conn.(interface{ File() (*os.File, error) }); ok {
		return socket.File()
	}

	return nil, fmt.Errorf("export the guest's socket: %w", os.ErrInvalid)
}

// Limit is what bounds a started proxy, which nothing does here yet.
type Limit struct{}

// LimitMemory limits nothing here.
func LimitMemory(*os.Process) (*Limit, error) { return new(Limit), nil }

// Close reports that the proxy didn't go over a limit, as it has none here.
func (*Limit) Close() (bool, error) { return false, nil }
