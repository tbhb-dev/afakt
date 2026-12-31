// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc_test

import (
	"io"
	"net"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// Safety: a descriptor that the proxy sends over the control socket doesn't get into the supervisor, which reads that
// socket without room for one. The second case takes it with room, which shows that the test would see it.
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

			conn, proxy, err := proxyproc.SocketPair()
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _, _ = conn.Close(), proxy.Close() })

			sent, err := os.CreateTemp(t.TempDir(), "sent")
			if err != nil {
				t.Fatal(err)
			}

			var file unix.Stat_t

			err = unix.Fstat(int(sent.Fd()), &file)
			if err != nil {
				t.Fatal(err)
			}

			err = unix.Sendmsg(int(proxy.Fd()), []byte("x"), unix.UnixRights(int(sent.Fd())), nil, 0)
			if err != nil {
				t.Fatal(err)
			}

			_ = sent.Close()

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

// receive reads one byte with room for what comes along.
func receive(conn any, room int) error {
	source, ok := conn.(interface {
		ReadMsgUnix(data, control []byte) (int, int, int, *net.UnixAddr, error)
	})
	if !ok {
		return os.ErrInvalid
	}

	_, _, _, _, err := source.ReadMsgUnix(make([]byte, 1), make([]byte, room))

	return err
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
