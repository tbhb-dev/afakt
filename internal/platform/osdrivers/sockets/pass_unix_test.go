// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets_test

import (
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// socketPair returns both ends of a new pair of connected Unix sockets.
func socketPair(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	near, far := os.NewFile(uintptr(pair[0]), "near"), os.NewFile(uintptr(pair[1]), "far")

	t.Cleanup(func() {
		_ = near.Close()
		_ = far.Close()
	})

	return near, far
}

func connection(t *testing.T, file *os.File) net.Conn {
	t.Helper()

	conn, err := net.FileConn(file)
	if err != nil || conn == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// A socket that one end passes on arrives as a connection to the same peer, and no more come once the sender closed.
func TestPass(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)
	out := connection(t, sender)
	_ = sender.Close()

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = passed.Close() })

	near, far := socketPair(t)

	done := passOn(out, near)

	got, err := passed.Accept()
	if err != nil || got == nil {
		panic(err)
	}

	defer func() { _ = got.Close() }()

	err = <-done
	if err != nil {
		t.Fatal(err)
	}

	_, err = far.WriteString("hello")
	if err != nil {
		t.Fatal(err)
	}

	read := make([]byte, len("hello"))

	_, err = io.ReadFull(got, read)
	if err != nil || string(read) != "hello" {
		t.Fatalf("read %q, %v over the passed socket", read, err)
	}

	_ = out.Close()

	_, err = passed.Accept()
	if !errors.Is(err, io.EOF) {
		t.Errorf("after the sender closed, Accept returned %v", err)
	}
}

// passOn passes file in the background, because Pass waits for the other end to take it.
func passOn(to net.Conn, file *os.File) <-chan error {
	done := make(chan error, 1)

	go func() {
		err := sockets.Pass(to, file)
		_ = file.Close() // As a caller does, once Pass has returned.

		done <- err
	}()

	return done
}

func waitPass(t *testing.T, done <-chan error) {
	t.Helper()

	err := <-done
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: what's unread in a socket still arrives when the sender closes its copy after Pass, although other sockets
// close before the other end takes it. macOS throws it away if only a message in flight holds the socket then.
func TestPassKeepsWhatIsUnread(t *testing.T) {
	t.Parallel()

	const unread = "unread"

	sender, receiver := socketPair(t)
	out := connection(t, sender)

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil {
		panic(err)
	}

	near, far := socketPair(t)

	_, err = far.WriteString(unread)
	if err != nil {
		t.Fatal(err)
	}

	done := passOn(out, near)

	select {
	case err := <-done:
		t.Fatalf("Pass returned %v before the other end took the socket", err)
	case <-time.After(100 * time.Millisecond):
	}

	// macOS looks for sockets to throw away when a Unix socket closes.
	one, other := socketPair(t)
	_, _ = one.Close(), other.Close()

	got, err := passed.Accept()
	if err != nil || got == nil {
		panic(err)
	}

	defer func() { _ = got.Close() }()

	waitPass(t, done)

	read := make([]byte, len(unread))

	_, err = io.ReadFull(got, read)
	if err != nil || string(read) != unread {
		t.Errorf("read %q, %v over the passed socket", read, err)
	}
}

// Bytes without a socket, a file that's no socket, and a connection that carries no descriptors are all refused.
func TestPassRefuses(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)
	out := connection(t, sender)

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil || passed.Addr() == nil {
		panic(err)
	}

	_, err = out.Write([]byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := passed.Accept()
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("a byte without a socket gave %v, %v", got, err)
	}

	file, err := os.CreateTemp(t.TempDir(), "passed")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	done := passOn(out, file)

	got, err = passed.Accept()
	if err == nil {
		t.Errorf("took a file for a connection: %v", got)
	}

	err = <-done
	if err != nil {
		t.Error(err)
	}
}

// Liveness: the wait for the receipt ends when the other end closes, and at a deadline.
func TestPassStopsWaiting(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(out, other net.Conn) error{
		"the other end closes": func(_, other net.Conn) error { return other.Close() },
		"a deadline":           func(out, _ net.Conn) error { return out.SetDeadline(time.Unix(1, 0)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sender, receiver := socketPair(t)
			out, other := connection(t, sender), connection(t, receiver)
			_ = receiver.Close() // the other copy of that end

			file, _ := socketPair(t)
			done := passOn(out, file)

			select {
			case err := <-done:
				t.Fatalf("Pass returned %v before anything happened", err)
			case <-time.After(100 * time.Millisecond):
			}

			err := end(out, other)
			if err != nil {
				t.Fatal(err)
			}

			select {
			case err := <-done:
				if err == nil {
					t.Error("Pass succeeded without a receipt")
				}
			case <-time.After(10 * time.Second):
				t.Fatal("Pass still waits")
			}
		})
	}
}

// Nothing arrives after Close, nothing can be passed to a closed end, and a pipe in memory carries no descriptors.
func TestPassNeedsAnOpenUnixSocket(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)
	out := connection(t, sender)

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	file, _ := socketPair(t)

	_ = passed.Close()
	_ = receiver.Close() // the other copy of that end

	_, err = passed.Accept()
	if err == nil {
		t.Error("accepted after Close")
	}

	err = sockets.Pass(out, file)
	if err == nil {
		t.Error("passed to a closed end")
	}

	plain, other := net.Pipe()
	defer func() { _, _ = plain.Close(), other.Close() }()

	_, err = sockets.Passed(plain)
	if !errors.Is(err, os.ErrInvalid) || !errors.Is(sockets.Pass(plain, file), os.ErrInvalid) {
		t.Error("a pipe in memory carries no descriptors")
	}
}

// openCopies counts the open descriptors of file.
func openCopies(t *testing.T, file *os.File) int {
	t.Helper()

	const most = 4096

	var want unix.Stat_t

	err := unix.Fstat(int(file.Fd()), &want)
	if err != nil {
		t.Fatal(err)
	}

	count := 0

	for descriptor := range most {
		var open unix.Stat_t

		if unix.Fstat(descriptor, &open) == nil && open.Dev == want.Dev && open.Ino == want.Ino {
			count++
		}
	}

	return count
}

// sendMany sends count descriptors of file over to, with one byte.
func sendMany(t *testing.T, to, file *os.File, count int) {
	t.Helper()

	rights := unix.UnixRights(slices.Repeat([]int{int(file.Fd())}, count)...)

	err := unix.Sendmsg(int(to.Fd()), []byte("x"), rights, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
}

// sentFile is a new file, whose copies can be counted.
func sentFile(t *testing.T) *os.File {
	t.Helper()

	file, err := os.CreateTemp(t.TempDir(), "sent")
	if err != nil || file == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	t.Cleanup(func() { _ = file.Close() })

	return file
}

// mostSent is as many descriptors as one send carries here: Linux takes no more.
const mostSent = 253

// Safety: the descriptors of one send don't stay open with a reader that wants only the bytes. The bytes and the end
// of the stream arrive as before.
func TestNoDescriptorStaysOpenAfterARead(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)

	plain, err := sockets.WithoutDescriptors(connection(t, receiver))
	if err != nil || plain == nil {
		panic(err)
	}

	file := sentFile(t)
	sendMany(t, sender, file, mostSent)
	_ = sender.Close()

	read, err := plain.Read(nil)
	if read != 0 || err != nil {
		t.Errorf("a read without room gave %d, %v", read, err)
	}

	got, err := io.ReadAll(plain)
	if err != nil || string(got) != "x" {
		t.Errorf("read %q, %v", got, err)
	}

	if open := openCopies(t, file); open != 1 {
		t.Errorf("%d descriptors of the file are open, want the sender's one", open)
	}
}

// Safety: a receiver that wants one socket keeps none of the descriptors of a send with more.
func TestNoDescriptorStaysOpenAfterARefusedAccept(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil {
		panic(err)
	}

	file := sentFile(t)
	sendMany(t, sender, file, mostSent)

	conn, err := passed.Accept()
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("many descriptors gave %v, %v", conn, err)
	}

	if open := openCopies(t, file); open != 1 {
		t.Errorf("%d descriptors of the file are open, want the sender's one", open)
	}
}

// Only a Unix socket can be read without its descriptors.
func TestWithoutDescriptorsNeedsAUnixSocket(t *testing.T) {
	t.Parallel()

	plain, other := net.Pipe()
	defer func() { _, _ = plain.Close(), other.Close() }()

	conn, err := sockets.WithoutDescriptors(plain)
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("got %v, %v", conn, err)
	}
}

// A read that fails counts no bytes, as a [net.Conn] has to: a negative count makes a reader of it panic.
func TestAFailedReadCountsNothing(t *testing.T) {
	t.Parallel()

	_, receiver := socketPair(t)

	plain, err := sockets.WithoutDescriptors(connection(t, receiver))
	if err != nil || plain == nil {
		panic(err)
	}

	err = plain.SetReadDeadline(time.Now().Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}

	read, err := plain.Read(make([]byte, 1))
	if read != 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a read after its deadline gave %d, %v", read, err)
	}

	err = plain.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	read, err = plain.Read(make([]byte, 1))
	if read != 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a read that waited gave %d, %v", read, err)
	}
}
