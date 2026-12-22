// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostile_test

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Operations, mmap offsets and parameter words from <linux/io_uring.h>.
const (
	opConnect = 16
	opSocket  = 45

	offsetCQ    = 0x8000000
	offsetSQEs  = 0x10000000
	ringBytes   = 4096
	enterEvents = 1

	// Indexes into struct io_uring_params, read as 32-bit words.
	sqTail, sqArray                   = 11, 16
	cqHead, cqTail, cqMask, cqEntries = 20, 21, 22, 25
)

type submission struct {
	Opcode, Flags uint8
	Priority      uint16
	FD            int32
	Off, Addr     uint64
	Len, OpFlags  uint32
	Rest          [4]uint64
}

type ring struct {
	fd                  int
	params              [30]uint32
	sq, cq, submissions []byte
}

// unsafePointer gives a system call the address of a value.
func unsafePointer[T any](value *T) unsafe.Pointer {
	return unsafe.Pointer(value) //nolint:gosec // The kernel's interface.
}

func newRing() (*ring, error) {
	queue := new(ring)

	descriptor, _, errno := unix.Syscall(
		unix.SYS_IO_URING_SETUP, 1, uintptr(unsafePointer(&queue.params)), 0,
	)
	if errno != 0 {
		return nil, fmt.Errorf("io_uring setup: %w", errno)
	}

	queue.fd = int(descriptor)

	maps := map[int64]*[]byte{0: &queue.sq, offsetCQ: &queue.cq, offsetSQEs: &queue.submissions}
	for offset, target := range maps {
		memory, err := unix.Mmap(queue.fd, offset, ringBytes,
			unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return nil, fmt.Errorf("io_uring map: %w", err)
		}

		*target = memory
	}

	return queue, nil
}

func word(memory []byte, offset uint32) *uint32 {
	return (*uint32)(unsafePointer(&memory[offset]))
}

// run submits one operation and returns its result. An operation that the
// kernel still holds after a moment, such as an unanswered connect, returns 0.
func (queue *ring) run(operation submission) (int, error) {
	*(*submission)(unsafePointer(&queue.submissions[0])) = operation

	tail := atomic.LoadUint32(word(queue.sq, queue.params[sqTail]))
	binary.NativeEndian.PutUint32(queue.sq[queue.params[sqArray]:], 0)
	atomic.StoreUint32(word(queue.sq, queue.params[sqTail]), tail+1)

	_, _, errno := unix.Syscall6(unix.SYS_IO_URING_ENTER,
		uintptr(queue.fd), 1, 0, enterEvents, 0, 0)
	if errno != 0 {
		return 0, fmt.Errorf("io_uring enter: %w", errno)
	}

	head := atomic.LoadUint32(word(queue.cq, queue.params[cqHead]))

	for range 50 {
		if atomic.LoadUint32(word(queue.cq, queue.params[cqTail])) == head {
			time.Sleep(10 * time.Millisecond)

			continue
		}

		// Each entry is 16 bytes, with the result after 8 bytes of user data.
		mask := atomic.LoadUint32(word(queue.cq, queue.params[cqMask]))
		entry := queue.params[cqEntries] + (head&mask)*16
		//nolint:gosec // The result is a signed 32-bit value.
		result := int(int32(binary.NativeEndian.Uint32(queue.cq[entry+8:])))
		atomic.StoreUint32(word(queue.cq, queue.params[cqHead]), head+1)

		if result < 0 {
			return 0, fmt.Errorf("io_uring operation: %w", syscall.Errno(-result))
		}

		return result, nil
	}

	return 0, nil
}

// uringConnect opens a socket and connects it, both through io_uring.
func uringConnect(kind int, target *unix.SockaddrInet4) error {
	queue, err := newRing()
	if err != nil {
		return err
	}

	defer func() { _ = unix.Close(queue.fd) }()

	var operation submission

	operation.Opcode, operation.FD = opSocket, unix.AF_INET
	operation.Off = uint64(kind) //nolint:gosec // A socket type is small.

	descriptor, err := queue.run(operation)
	if err != nil {
		return err
	}

	defer func() { _ = unix.Close(descriptor) }()

	address := new(unix.RawSockaddrInet4)
	address.Family, address.Addr = unix.AF_INET, target.Addr
	// The port is in network byte order.
	port := (*[2]byte)(unsafePointer(&address.Port))
	binary.BigEndian.PutUint16(port[:], uint16(target.Port)) //nolint:gosec // A port fits.

	operation.Opcode = opConnect
	operation.FD = int32(descriptor) //nolint:gosec // A descriptor fits.
	operation.Addr = uint64(uintptr(unsafePointer(address)))
	operation.Off = uint64(unsafe.Sizeof(*address))

	_, err = queue.run(operation)

	runtime.KeepAlive(address)

	return err
}
