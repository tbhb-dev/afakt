// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc_test

import (
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// Safety: a descriptor that the proxy sends over the control socket doesn't get into the supervisor, which reads that
// socket for its bytes alone. The second case takes it with room, which shows that the test would see it, and then
// closes it.
func TestNoDescriptorArrivesOnTheControlSocket(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]struct {
		room int
		want int
	}{
		"read as the supervisor reads":  {0, 0},
		"received with room for it too": {unix.CmsgSpace(4), 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			conn, file := sendDescriptor(t)

			var (
				own []int
				err error
			)

			if run.room == 0 {
				_, err = io.ReadFull(conn, make([]byte, 1))
			} else {
				own, err = receive(conn, run.room)
			}

			if err != nil {
				t.Fatal(err)
			}

			if got := descriptorsOf(file); got != run.want {
				t.Errorf("%d descriptors of the sent file are open, want %d", got, run.want)
			}

			closeAll(t, own)
		})
	}
}

// sendDescriptor sends the descriptor of a new file from the proxy's end of a control socket, and closes the sender's
// own one. It returns the supervisor's end, and what identifies the file.
func sendDescriptor(t *testing.T) (net.Conn, unix.Stat_t) {
	t.Helper()

	var file unix.Stat_t

	conn, proxy, err := proxyproc.SocketPair()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
		_ = proxy.Close()
	})

	sent, err := os.CreateTemp(t.TempDir(), "sent")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = sent.Close() }()

	err = unix.Fstat(int(sent.Fd()), &file)
	if err != nil {
		t.Fatal(err)
	}

	err = unix.Sendmsg(int(proxy.Fd()), []byte("x"), unix.UnixRights(int(sent.Fd())), nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	return conn, file
}

func closeAll(t *testing.T, descriptors []int) {
	t.Helper()

	for _, descriptor := range descriptors {
		err := unix.Close(descriptor)
		if err != nil {
			t.Error(err)
		}
	}
}

// receive reads one byte with room for what comes along, and returns the descriptors in it.
func receive(conn any, room int) ([]int, error) {
	source, ok := conn.(interface {
		ReadMsgUnix(data, control []byte) (int, int, int, *net.UnixAddr, error)
	})
	if !ok {
		return nil, os.ErrInvalid
	}

	control := make([]byte, room)

	read, received, _, _, err := source.ReadMsgUnix(make([]byte, 1), control)
	if err != nil || read != 1 || received == 0 {
		return nil, fmt.Errorf("read %d bytes and %d of control: %w", read, received, err)
	}

	messages, err := unix.ParseSocketControlMessage(control[:received])
	if err != nil || len(messages) != 1 {
		return nil, fmt.Errorf("read %d control messages: %w", len(messages), err)
	}

	descriptors, err := unix.ParseUnixRights(&messages[0])
	if err != nil {
		return nil, fmt.Errorf("read the descriptors: %w", err)
	}

	return descriptors, nil
}

// descriptorsOf counts the open descriptors of file.
func descriptorsOf(file unix.Stat_t) int {
	const most = 4096

	count := 0

	for descriptor := range most {
		var open unix.Stat_t

		if unix.Fstat(descriptor, &open) == nil && open.Dev == file.Dev && open.Ino == file.Ino {
			count++
		}
	}

	return count
}

func TestPassesServerSockets(t *testing.T) {
	t.Parallel()

	if !proxyproc.PassesServerSockets() {
		t.Error("Unix passes connected server sockets to the workload proxy")
	}
}
