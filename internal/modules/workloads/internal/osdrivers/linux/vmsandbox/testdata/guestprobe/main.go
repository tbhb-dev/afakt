// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Command guestprobe is the kernel boot test's program on both ends of vsock.
// "guest PORT" reports the Landlock version and calls the host. "host SOCKET"
// answers one such call on the Unix socket the hypervisor connects to.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/mdlayher/vsock"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/vmsandbox"
)

const (
	hostCID  = 2
	request  = "call from the guest\n"
	response = "answer from the host\n"
	// The guest must boot and call within this time.
	deadline = 60 * time.Second
)

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

var (
	errUsage      = errors.New("usage: guestprobe guest PORT | host SOCKET")
	errOldKernel  = errors.New("landlock: the guest kernel is too old for the launcher")
	errUnexpected = errors.New("unexpected message")
)

func main() {
	err := run(context.Background(), os.Args[1:], os.Stdout)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) != 2 { //nolint:mnd // The mode and its argument.
		return errUsage
	}

	switch args[0] {
	case "guest":
		port, err := strconv.ParseUint(args[1], 10, 32)
		if err != nil {
			return fmt.Errorf("port: %w", err)
		}

		return guest(uint32(port), out)
	case "host":
		return host(ctx, args[1], out)
	default:
		return errUsage
	}
}

func guest(port uint32, out io.Writer) error {
	abi, _, errno := unix.Syscall(
		unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION,
	)
	if errno != 0 {
		return fmt.Errorf("landlock: query the ABI: %w", errno)
	}

	_, _ = fmt.Fprintf(out, "landlock: guest ABI %d, launcher needs %d\n",
		abi, vmsandbox.MinimumLandlockABI)

	if abi < vmsandbox.MinimumLandlockABI {
		return errOldKernel
	}

	conn, err := vsock.Dial(hostCID, port, nil)
	if err != nil {
		return fmt.Errorf("vsock: dial the host: %w", err)
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetDeadline(time.Now().Add(deadline))
	if err != nil {
		return fmt.Errorf("vsock: set the deadline: %w", err)
	}

	_, err = io.WriteString(conn, request)
	if err != nil {
		return fmt.Errorf("vsock: write: %w", err)
	}

	return expect(conn, response, out)
}

func host(ctx context.Context, path string, out io.Writer) error {
	var config net.ListenConfig

	listener, err := config.Listen(ctx, "unix", path)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	defer func() { _ = listener.Close() }()

	unixListener, ok := listener.(*net.UnixListener)
	if !ok {
		return fmt.Errorf("listen: %T: %w", listener, errors.ErrUnsupported)
	}

	err = unixListener.SetDeadline(time.Now().Add(deadline))
	if err != nil {
		return fmt.Errorf("listen: set the deadline: %w", err)
	}

	conn, err := listener.Accept()
	if err != nil {
		return fmt.Errorf("accept: %w", err)
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetDeadline(time.Now().Add(deadline))
	if err != nil {
		return fmt.Errorf("set the deadline: %w", err)
	}

	err = expect(conn, request, out)
	if err != nil {
		return err
	}

	_, err = io.WriteString(conn, response)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}

	return nil
}

// expect reads one line, reports it and compares it with want.
func expect(conn io.Reader, want string, out io.Writer) error {
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	_, _ = fmt.Fprintf(out, "vsock: received %q\n", line)

	if line != want {
		return fmt.Errorf("%q: %w", line, errUnexpected)
	}

	return nil
}
