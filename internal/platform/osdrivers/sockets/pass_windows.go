// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	winsockVersion = 0x202
	fromInfo       = -1   // FROM_PROTOCOL_INFO
	noInherit      = 0x80 // WSA_FLAG_NO_HANDLE_INHERIT
	// takeLimit is how long the program that gets a socket may take to make it its own.
	takeLimit = 10 * time.Second
	// waiting is the most sockets that arrived and that nothing has accepted yet.
	waiting = 64
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Channel is one end of a pipe without a name. Windows has no descriptors in control messages, so sockets pass over
// it as descriptions that [windows.WSADuplicateSocket] makes for one process.
type Channel struct {
	*os.File

	peer atomic.Pointer[os.Process] // The process at the other end, or nil if nothing passes from this end.
}

// NewChannel takes over handle, one end of a pipe for overlapped I/O, as a connection.
func NewChannel(handle windows.Handle, name string) *Channel {
	return &Channel{File: os.NewFile(uintptr(handle), name), peer: atomic.Pointer[os.Process]{}}
}

// To names the process that has the other end, which [Pass] makes its copies for.
func (c *Channel) To(process *os.Process) { c.peer.Store(process) }

// LocalAddr names the pipe, which has no address.
func (*Channel) LocalAddr() net.Addr { return address("pipe") }

// RemoteAddr names the pipe, which has no address.
func (*Channel) RemoteAddr() net.Addr { return address("pipe") }

// Pass passes a copy of a socket to the program at the other end of to, a [*Channel] that names it. It returns once
// that program has the socket, so the caller may close file.
func Pass(to net.Conn, file *os.File) error {
	err := PassHandle(to, windows.Handle(file.Fd()))
	runtime.KeepAlive(file)

	return err
}

// PassHandle passes a copy of socket to the program at the other end of to, a [*Channel] that names it. It returns
// once that program has the socket, so the caller may close its own socket.
func PassHandle(to net.Conn, socket windows.Handle) error {
	channel, ok := to.(*Channel)
	if !ok || channel.peer.Load() == nil {
		return fmt.Errorf("pass a socket: %w", os.ErrInvalid)
	}

	var (
		info   windows.WSAProtocolInfo
		failed error
	)

	peer := channel.peer.Load()

	// The open handle keeps the other program's ID from going to another process meanwhile.
	err := peer.WithHandle(func(uintptr) {
		failed = windows.WSADuplicateSocket(socket, uint32(peer.Pid), &info)
	})

	err = errors.Join(err, failed)
	if err != nil {
		return fmt.Errorf("pass a socket: %w", err)
	}

	err = channel.SetDeadline(time.Now().Add(takeLimit))
	if err != nil {
		return fmt.Errorf("pass a socket: %w", err)
	}

	err = binary.Write(channel, binary.LittleEndian, &info)
	if err != nil {
		return fmt.Errorf("pass a socket: %w", err)
	}

	// Windows drops the connection if its last other handle closes before the other program has one.
	_, err = io.ReadFull(channel, make([]byte, 1))
	if err != nil {
		return fmt.Errorf("pass a socket: %w", err)
	}

	return nil
}

// Passed returns the connections that [Pass] sends over from, a [*Channel], one for each Accept, until the sender
// closes its end. Closing the listener closes from.
func Passed(from net.Conn) (net.Listener, error) {
	channel, ok := from.(*Channel)
	if !ok {
		return nil, fmt.Errorf("receive passed sockets: %w", os.ErrInvalid)
	}

	var data windows.WSAData

	err := windows.WSAStartup(winsockVersion, &data)
	if err != nil {
		return nil, fmt.Errorf("receive passed sockets: %w", err)
	}

	listener := &passed{channel: channel, sockets: make(chan net.Conn, waiting), failed: nil}

	// As the kernel does elsewhere, take each socket as it arrives, so that the sender doesn't wait for an Accept.
	go listener.receive()

	return listener, nil
}

type passed struct {
	channel *Channel
	sockets chan net.Conn
	failed  error // Why no more come, published by closing sockets.
}

func (p *passed) Close() error   { return errors.Join(p.channel.Close()) }
func (p *passed) Addr() net.Addr { return p.channel.LocalAddr() }

// Accept returns the next connection. It returns [io.EOF] once no more come.
func (p *passed) Accept() (net.Conn, error) {
	conn, open := <-p.sockets
	if !open {
		return nil, p.failed
	}

	return conn, nil
}

func (p *passed) receive() {
	defer close(p.sockets)

	for {
		conn, err := take(p.channel)
		if err != nil {
			p.failed = err

			return
		}

		select {
		case p.sockets <- conn:
		default: // More than anything accepts. The sender's next try gets its turn.
			_ = conn.Close()
		}
	}
}

// take reads one socket's description, makes this process's copy, and says so.
func take(channel *Channel) (net.Conn, error) {
	var info windows.WSAProtocolInfo

	err := binary.Read(channel, binary.LittleEndian, &info)
	if errors.Is(err, io.EOF) || errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		return nil, io.EOF
	}

	if err != nil {
		return nil, fmt.Errorf("receive a passed socket: %w", err)
	}

	handle, err := windows.WSASocket(fromInfo, fromInfo, fromInfo, &info, 0,
		windows.WSA_FLAG_OVERLAPPED|noInherit)
	if err != nil {
		return nil, fmt.Errorf("open a passed socket: %w", err)
	}

	conn, err := newSocket(handle)
	if err != nil {
		return nil, fmt.Errorf("open a passed socket: %w", err)
	}

	_, err = channel.Write([]byte{0})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("receive a passed socket: %w", err), conn.Close())
	}

	return conn, nil
}
