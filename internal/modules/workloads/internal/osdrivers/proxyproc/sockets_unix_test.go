// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc_test

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// A guest's connection that can't be handed over is an error, and not a proxy
// without a guest.
func TestExportRefuses(t *testing.T) {
	t.Parallel()

	near, far := net.Pipe()

	t.Cleanup(func() { _, _ = near.Close(), far.Close() })

	closed := accepted(t)

	err := closed.Close()
	if err != nil {
		t.Fatal(err)
	}

	for name, variant := range map[string]struct {
		guest net.Conn
		want  error
	}{
		"no socket":       {near, os.ErrInvalid},
		"a closed socket": {closed, net.ErrClosed},
	} {
		socket, err := proxyproc.Export(variant.guest)
		if socket != nil || !errors.Is(err, variant.want) {
			t.Errorf("%s: got %v and %v; want %v", name, socket, err, variant.want)
		}
	}
}

// A supervisor without a descriptor left for the copy of the guest's socket
// closes the connection. It's not parallel, because it takes every descriptor of
// this program.
func TestExportWithoutDescriptors(t *testing.T) {
	// Setenv keeps other tests from running beside this one.
	t.Setenv("AFAKT_TEST_ALONE", "1")

	guest := accepted(t)

	takeAllBut(t, 0)

	socket, err := proxyproc.Export(guest)
	if socket != nil || !errors.Is(err, syscall.EMFILE) {
		t.Fatalf("got %v and %v; want %v", socket, err, syscall.EMFILE)
	}

	// The connection's descriptor is free again.
	again, err := syscall.Dup(int(os.Stderr.Fd()))
	if err != nil {
		t.Fatal("the guest's connection stayed open:", err)
	}

	_ = syscall.Close(again)
}

// A supervisor without descriptors for all connections keeps none. It's not
// parallel, because it takes the descriptors of this program.
func TestNewLinksWithoutDescriptors(t *testing.T) {
	// The first pair fails with one free descriptor, the second with three, and the third with five.
	for _, free := range []int{1, 3, 5} {
		t.Run(strconv.Itoa(free), func(t *testing.T) {
			// Setenv keeps other tests from running beside this one.
			t.Setenv("AFAKT_TEST_ALONE", "1")

			// The first socket starts what Go needs for every socket.
			accepted(t)
			takeAllBut(t, free)

			links, control, err := proxyproc.NewLinks()
			if links != nil || control != nil || !errors.Is(err, syscall.EMFILE) {
				t.Fatalf("got %v, %v and %v; want %v", links, control, err, syscall.EMFILE)
			}

			for range free {
				again, err := syscall.Dup(int(os.Stderr.Fd()))
				if err != nil {
					t.Fatal("a descriptor stayed open:", err)
				}

				defer func() { _ = syscall.Close(again) }()
			}
		})
	}
}

// Once handed over, the supervisor holds none of the proxy's ends, so that it
// sees the proxy's death, and the links can't be handed over again.
func TestLinksAreHandedOverOnce(t *testing.T) {
	t.Parallel()

	links, control, err := proxyproc.NewLinks()
	if err != nil || links == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = control.Close() })

	described, guests, servers, err := links.Describe(nil)
	if err != nil || described != nil || guests == nil || servers == nil {
		t.Fatalf("got %q, %v, %v and %v", described, guests, servers, err)

		return
	}

	t.Cleanup(func() {
		_ = guests.Close()
		_ = servers.Close()
	})

	// Nothing has started with the proxy's ends, so all three connections have ended.
	expectEOF(t, "guests", guests)
	expectEOF(t, "control", control)
	expectEOF(t, "servers", servers)

	again, _, _, err := links.Describe(nil)
	if err == nil || again != nil {
		t.Error("the links were handed over twice")
	}

	err = links.Close()
	if err != nil {
		t.Error(err)
	}
}

func expectEOF(t *testing.T, name string, conn net.Conn) {
	t.Helper()

	_, err := conn.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Errorf("%s: got %v", name, err)
	}
}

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

// accepted returns a guest's connection as the supervisor accepts it.
func accepted(t *testing.T) net.Conn {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	far, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = far.Close() })

	guest, err := listener.Accept()
	if err != nil || guest == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = guest.Close() })

	return guest
}

// takeAllBut lowers the limit of descriptors, and fills it up to free of them. The
// test's end gives everything back.
func takeAllBut(t *testing.T, free int) {
	t.Helper()

	var old syscall.Rlimit

	err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &old)
	if err != nil {
		t.Fatal(err)
	}

	low := old
	low.Cur = min(old.Cur, 256)

	held := map[int]bool{}

	t.Cleanup(func() {
		for descriptor := range held {
			_ = syscall.Close(descriptor)
		}

		err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &old)
		if err != nil {
			t.Error(err)
		}
	})

	err = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &low)
	if err != nil {
		t.Fatal(err)
	}

	for {
		descriptor, err := syscall.Dup(int(os.Stderr.Fd()))
		if errors.Is(err, syscall.EMFILE) {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		held[descriptor] = true
	}

	if len(held) < free {
		t.Fatal("too few descriptors to give back:", len(held))
	}

	giveBack(t, held, free)
}

// giveBack closes free of the descriptors in held. Any of them can go back.
func giveBack(t *testing.T, held map[int]bool, free int) {
	t.Helper()

	for descriptor := range held {
		if free == 0 {
			break
		}

		err := syscall.Close(descriptor)
		if err != nil {
			t.Fatal("no descriptor was free:", err)
		}

		delete(held, descriptor)

		free--
	}
}
