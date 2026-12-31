// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc_test

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// Safety: a descriptor that the proxy sends over the control socket doesn't get into the supervisor, which reads that
// socket without room for one. The second case takes it with room, which shows that the test would see it. This holds
// on Linux only: on macOS, a plain read can leave the descriptor open.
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

			var err error

			if run.room == 0 {
				_, err = io.ReadFull(conn, make([]byte, 1))
			} else {
				err = receive(conn, run.room)
			}

			if err != nil {
				t.Fatal(err)
			}

			if got := descriptorsOf(file); got != run.want {
				t.Errorf("%d descriptors of the sent file are open, want %d", got, run.want)
			}
		})
	}
}

// sendDescriptor sends the descriptor of a new file from the proxy's end of a control socket, and closes the sender's
// own one. It returns the supervisor's end, and what identifies the file.
func sendDescriptor(t *testing.T) (net.Conn, unix.Stat_t) {
	t.Helper()

	var file unix.Stat_t

	links, guests, conn, err := proxyproc.NewLinks()
	if err != nil || links == nil || guests == nil || conn == nil {
		t.Fatal(err)

		return nil, file
	}

	t.Cleanup(func() {
		_ = guests.Close()
		_ = conn.Close()
		_ = links.Close()
	})

	cmd := new(exec.Cmd)
	links.Attach(cmd)

	proxy := cmd.ExtraFiles[1] // The control socket comes second.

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

// receive reads one byte with room for what comes along.
func receive(conn any, room int) error {
	source, ok := conn.(interface {
		ReadMsgUnix(data, control []byte) (int, int, int, *net.UnixAddr, error)
	})
	if !ok {
		return os.ErrInvalid
	}

	read, control, _, _, err := source.ReadMsgUnix(make([]byte, 1), make([]byte, room))
	if err != nil || read != 1 || control == 0 {
		return fmt.Errorf("read %d bytes and %d of control: %w", read, control, err)
	}

	return nil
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
