// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	chunkSize    = 32768
	pollInterval = 100 * time.Millisecond
)

// Input copies framed stdin until EOF or a disconnect.
func Input(conn net.Conn, dest io.Writer) {
	for {
		frame, err := Read(conn)
		if err != nil || frame.Kind != "stdin" {
			return
		}

		_, err = dest.Write(frame.Data)
		if err != nil {
			return
		}
	}
}

// Dial connects to a guest loopback listener.
func Dial(conn net.Conn, port uint16) error {
	var dialer net.Dialer

	dialer.Timeout = time.Second

	dest, err := dialer.DialContext(context.Background(), "tcp4", fmt.Sprint("127.0.0.1:", port))
	if err != nil {
		return fmt.Errorf("dial guest port: %w", err)
	}

	defer func() { _ = dest.Close() }()

	go func() {
		Input(conn, dest)

		if tcp, ok := dest.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
	}()

	buf := make([]byte, chunkSize)
	for {
		count, readErr := dest.Read(buf)
		if count > 0 {
			err = Send(conn, Frame{Kind: "stdout", Data: buf[:count], Offset: 0})
			if err != nil {
				return err
			}
		}

		if errors.Is(readErr, io.EOF) {
			return nil
		}

		if readErr != nil {
			return fmt.Errorf("read guest port: %w", readErr)
		}
	}
}

type listeners map[uint64]bool

func (ports listeners) scan(data []byte) {
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[3] != "0A" {
			continue
		}

		_, hexPort, _ := strings.Cut(fields[1], ":")

		port, err := strconv.ParseUint(hexPort, 16, 16)
		if err == nil {
			ports[port] = true
		}
	}
}

func (ports listeners) changes(conn net.Conn, other listeners, kind string) error {
	for port := range ports {
		if other[port] {
			continue
		}

		err := Send(conn, Frame{Kind: kind, Offset: port, Data: nil})
		if err != nil {
			return err
		}
	}

	return nil
}

// Watch reports listener changes without granting access to the ports.
func Watch(conn net.Conn) error {
	old := listeners{}
	done := make(chan struct{})

	go func() { _, _ = Read(conn); close(done) }()

	for {
		current := listeners{}

		for _, file := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
			data, err := os.ReadFile(file) //nolint:gosec // Both proc paths are fixed above.
			if err != nil {
				return fmt.Errorf("read listeners: %w", err)
			}

			current.scan(data)
		}

		err := current.changes(conn, old, "listening")
		if err != nil {
			return err
		}

		err = old.changes(conn, current, "closed")
		if err != nil {
			return err
		}

		old = current

		select {
		case <-done:
			return nil
		case <-time.After(pollInterval):
		}
	}
}
