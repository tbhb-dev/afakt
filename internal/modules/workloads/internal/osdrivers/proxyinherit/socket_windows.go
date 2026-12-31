// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyinherit

import (
	"errors"
	"io"
	"math"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// The errortype analyzer needs this to know how net.OpError is used.
var _ error = (*net.OpError)(nil)

// chunk is the most bytes of one read or write, which go through the socket's own buffers.
const chunk = 64 << 10

// socket is a copy of a socket that another process accepted. That process tied the socket to its own completion
// port, which Windows allows once for a socket, so Go's network code can't take it. Each read and write waits for an
// event of its own.
type socket struct {
	handle      windows.Handle
	read, write half
	closed      windows.Handle // Set once, and stays set.
	gone        atomic.Bool
	once        sync.Once
}

// half is one direction of a socket.
type half struct {
	busy  sync.Mutex     // One read or write at a time.
	done  windows.Handle // The end of the one that's going.
	moved windows.Handle // The deadline has changed.

	lock     sync.Mutex // Guards deadline, and moved against a close.
	deadline time.Time

	// Windows writes into these while a read or write is going, so they stay in the socket, on the heap.
	overlapped windows.Overlapped
	buffer     windows.WSABuf
	count      uint32
	flags      uint32
	data       [chunk]byte
}

func newSocket(handle windows.Handle) (*socket, error) {
	made := &socket{handle: handle}

	var failed error

	event := func(manual uint32) windows.Handle {
		created, err := windows.CreateEvent(nil, manual, 0, nil)
		failed = errors.Join(failed, err)

		return created
	}

	made.closed = event(1)
	made.read.done, made.read.moved = event(1), event(0)
	made.write.done, made.write.moved = event(1), event(0)

	if failed != nil {
		return nil, errors.Join(failed, made.Close())
	}

	return made, nil
}

// Read reads what has arrived, and fails with [io.EOF] once the other end has closed.
func (s *socket) Read(into []byte) (int, error) {
	if len(into) == 0 {
		return 0, nil
	}

	s.read.busy.Lock()
	defer s.read.busy.Unlock()

	count, err := s.transfer(&s.read, func(h *half) error {
		h.buffer = windows.WSABuf{Len: uint32(min(len(into), chunk)), Buf: &h.data[0]}
		h.flags = 0

		return windows.WSARecv(s.handle, &h.buffer, 1, &h.count, &h.flags, &h.overlapped, nil)
	})
	copy(into, s.read.data[:count])

	if err == nil && count == 0 {
		return 0, io.EOF
	}

	return count, failed("read", err)
}

// Write sends all of from.
func (s *socket) Write(from []byte) (int, error) {
	s.write.busy.Lock()
	defer s.write.busy.Unlock()

	written := 0

	for written < len(from) {
		count, err := s.transfer(&s.write, func(h *half) error {
			size := copy(h.data[:], from[written:])
			h.buffer = windows.WSABuf{Len: uint32(size), Buf: &h.data[0]}

			return windows.WSASend(s.handle, &h.buffer, 1, &h.count, 0, &h.overlapped, nil)
		})
		written += count

		if err != nil {
			return written, failed("write", err)
		}
	}

	return written, nil
}

// transfer starts one read or write, and returns once it has ended. The caller holds h.busy.
func (s *socket) transfer(h *half, start func(*half) error) (int, error) {
	if s.gone.Load() {
		return 0, net.ErrClosed
	}

	_, left := h.left()
	if !left {
		return 0, os.ErrDeadlineExceeded
	}

	// The low bit of the event keeps the end of this off the other process's completion port.
	h.overlapped = windows.Overlapped{HEvent: h.done | 1}

	err := start(h)
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return 0, err
	}

	cause := s.await(h)

	var count, flags uint32

	err = windows.WSAGetOverlappedResult(s.handle, &h.overlapped, &count, false, &flags)
	if cause != nil && errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
		err = cause
	}

	return int(count), err
}

// await returns once Windows is done with the read or write of h. A close or the deadline cancels it, and is then
// the error.
func (s *socket) await(h *half) error {
	events := []windows.Handle{h.done, h.moved, s.closed}

	for {
		var cause error

		wait, left := h.left()
		if !left {
			cause = os.ErrDeadlineExceeded
		} else {
			event, err := windows.WaitForMultipleObjects(events, false, wait)

			switch {
			case err != nil:
				cause = err
			case event == windows.WAIT_OBJECT_0:
				return nil
			case event == windows.WAIT_OBJECT_0+2:
				cause = net.ErrClosed
			default: // The deadline moved, or the time is up.
				continue
			}
		}

		// It may have ended just now, so what counts is its result.
		_ = windows.CancelIoEx(s.handle, &h.overlapped)
		_, _ = windows.WaitForSingleObject(h.done, windows.INFINITE)

		return cause
	}
}

// left is how long a wait may take, in milliseconds, and false once the deadline has passed.
func (h *half) left() (uint32, bool) {
	h.lock.Lock()
	defer h.lock.Unlock()

	if h.deadline.IsZero() {
		return windows.INFINITE, true
	}

	left := time.Until(h.deadline)
	if left <= 0 {
		return 0, false
	}

	return uint32(min(left/time.Millisecond+1, math.MaxInt32)), true
}

// Close ends each read and write that's going, and gives the socket back.
func (s *socket) Close() error {
	var err error

	s.once.Do(func() {
		s.gone.Store(true)
		_ = windows.SetEvent(s.closed)

		s.read.busy.Lock()
		defer s.read.busy.Unlock()

		s.write.busy.Lock()
		defer s.write.busy.Unlock()

		err = errors.Join(windows.Closesocket(s.handle))

		for _, h := range []*half{&s.read, &s.write} {
			h.lock.Lock()
			_, _ = windows.CloseHandle(h.done), windows.CloseHandle(h.moved)
			h.done, h.moved = 0, 0
			h.lock.Unlock()
		}

		_ = windows.CloseHandle(s.closed)
	})

	return err
}

func (*socket) LocalAddr() net.Addr  { return address("guest") }
func (*socket) RemoteAddr() net.Addr { return address("guest") }

// SetDeadline sets both deadlines.
func (s *socket) SetDeadline(at time.Time) error {
	return errors.Join(s.SetReadDeadline(at), s.SetWriteDeadline(at))
}

// SetReadDeadline also ends a read that's going once at has passed.
func (s *socket) SetReadDeadline(at time.Time) error { return s.set(&s.read, at) }

// SetWriteDeadline also ends a write that's going once at has passed.
func (s *socket) SetWriteDeadline(at time.Time) error { return s.set(&s.write, at) }

func (s *socket) set(h *half, at time.Time) error {
	h.lock.Lock()
	defer h.lock.Unlock()

	if s.gone.Load() {
		return net.ErrClosed
	}

	h.deadline = at

	return errors.Join(windows.SetEvent(h.moved))
}

// address names a connection that has no address.
type address string

func (address) Network() string  { return "handover" }
func (a address) String() string { return string(a) }

func failed(op string, err error) error {
	if err == nil {
		return nil
	}

	return &net.OpError{Op: op, Net: "handover", Source: nil, Addr: address("guest"), Err: err}
}
