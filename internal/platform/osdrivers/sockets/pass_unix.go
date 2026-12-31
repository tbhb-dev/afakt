// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

const (
	// descriptorBytes is the size of one descriptor in a control message.
	descriptorBytes = 4
	// mostDescriptors is the most descriptors that one send can carry: 253 on Linux, and 254 on macOS.
	mostDescriptors = 254
)

// passer is a Unix socket that can send a descriptor, and read the receipt for it.
type passer interface {
	io.Reader
	WriteMsgUnix(data, control []byte, to *net.UnixAddr) (int, int, error)
}

// Pass passes the descriptor of a socket to the program at the other end of to, a Unix socket, and returns once
// [Passed] has taken it there. Only then may the caller close its own copy. macOS throws away what's unread in a
// socket that only a message in flight holds, and nothing more arrives on it.
func Pass(to net.Conn, file *os.File) error {
	socket, ok := to.(passer)
	if !ok {
		return fmt.Errorf("pass a socket: %w", os.ErrInvalid)
	}

	// A stream carries a descriptor only along with a byte.
	_, _, err := socket.WriteMsgUnix([]byte{0}, unix.UnixRights(int(file.Fd())), nil)
	if err != nil {
		return fmt.Errorf("pass a socket: %w", err)
	}

	// The other end's receipt. It ends with an error if that end closes, or at a deadline of to.
	_, err = io.ReadFull(socket, make([]byte, 1))
	if err != nil {
		return fmt.Errorf("wait for the receipt of a passed socket: %w", err)
	}

	return nil
}

// Passed returns the connections that [Pass] sends over from, one for each Accept, until the sender closes its end.
// Closing the listener closes from.
func Passed(from net.Conn) (net.Listener, error) {
	socket, ok := from.(*net.UnixConn)
	if !ok {
		return nil, fmt.Errorf("receive passed sockets: %w", os.ErrInvalid)
	}

	return passed{socket}, nil
}

type passed struct{ socket *net.UnixConn }

func (p passed) Close() error   { return errors.Join(p.socket.Close()) }
func (p passed) Addr() net.Addr { return p.socket.LocalAddr() }

// Accept receives the next connection. It returns [io.EOF] once no more come.
func (p passed) Accept() (net.Conn, error) {
	read, descriptors, err := receive(p.socket, make([]byte, 1))
	if read != 0 {
		// The receipt, for which the sender waits. A sender that's gone needs none.
		_, _ = p.socket.Write([]byte{0})
	}

	if err == nil && read != 0 && len(descriptors) != 1 {
		err = os.ErrInvalid
	}

	if err != nil || read == 0 {
		drop(descriptors)

		return nil, fmt.Errorf("receive a passed socket: %w", cmp.Or(err, io.EOF))
	}

	unix.CloseOnExec(descriptors[0])

	file := os.NewFile(uintptr(descriptors[0]), "passed")
	defer func() { _ = file.Close() }() // The connection has a copy.

	conn, err := net.FileConn(file)
	if err != nil {
		return nil, fmt.Errorf("open a passed socket: %w", err)
	}

	return conn, nil
}

// WithoutDescriptors returns conn, a Unix socket, so that no descriptor that the other end sends over it stays open
// in this program. Read it where only bytes are expected.
func WithoutDescriptors(conn net.Conn) (net.Conn, error) {
	socket, ok := conn.(*net.UnixConn)
	if !ok {
		return nil, fmt.Errorf("read a socket without its descriptors: %w", os.ErrInvalid)
	}

	return bytesOnly{socket}, nil
}

type bytesOnly struct{ *net.UnixConn }

// Read reads the socket's bytes, and closes each descriptor that came with them.
func (b bytesOnly) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil // ReadMsgUnix would take a byte and drop it.
	}

	read, descriptors, err := receive(b.UnixConn, data)
	drop(descriptors)

	return read, err
}

// receive reads once from socket, with room for each descriptor that can come along, and returns them too. A plain
// Read isn't enough: macOS opens the descriptors of a message in its reader also without room for them, and then
// nothing says which ones they are. The end of the stream is a bare [io.EOF].
func receive(socket *net.UnixConn, data []byte) (int, []int, error) {
	control := make([]byte, unix.CmsgSpace(mostDescriptors*descriptorBytes))

	read, received, _, _, failed := socket.ReadMsgUnix(data, control)

	// A failed receive can have -1 as its counts.
	read, received = max(read, 0), max(received, 0)

	// The descriptors are open already, however the read ended.
	descriptors, err := rights(control[:received])

	switch {
	case errors.Is(failed, io.EOF):
		return read, descriptors, io.EOF
	case failed != nil:
		return read, descriptors, fmt.Errorf("receive from a socket: %w", failed)
	default:
		return read, descriptors, err
	}
}

func drop(descriptors []int) {
	for _, descriptor := range descriptors {
		_ = unix.Close(descriptor)
	}
}

// rights are the descriptors in the control messages of one receive.
func rights(control []byte) ([]int, error) {
	messages, err := unix.ParseSocketControlMessage(control)
	if err != nil {
		return nil, fmt.Errorf("read the control messages: %w", err)
	}

	var descriptors []int

	for _, message := range messages {
		passed, err := unix.ParseUnixRights(&message)
		if err != nil {
			return descriptors, fmt.Errorf("read the passed descriptors: %w", err)
		}

		descriptors = append(descriptors, passed...)
	}

	return descriptors, nil
}
