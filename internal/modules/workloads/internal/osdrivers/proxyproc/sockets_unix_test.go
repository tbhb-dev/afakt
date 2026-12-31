// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyproc_test

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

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

// A guest's connection that can't be handed over is an error, and not a proxy
// without a guest.
func TestNewLinksRefuses(t *testing.T) {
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
		links, control, err := proxyproc.NewLinks(variant.guest)
		if links != nil || control != nil || !errors.Is(err, variant.want) {
			t.Errorf("%s: got %v, %v and %v; want %v", name, links, control, err, variant.want)
		}
	}
}

// A supervisor without a descriptor left for the control connection keeps no
// copy of the guest's socket. It's not parallel, because it takes every
// descriptor of this program.
func TestNewLinksWithoutDescriptors(t *testing.T) {
	// Setenv keeps other tests from running beside this one.
	t.Setenv("AFAKT_TEST_ALONE", "1")

	guest := accepted(t)

	takeAllButOne(t)

	links, control, err := proxyproc.NewLinks(guest)
	if links != nil || control != nil || !errors.Is(err, syscall.EMFILE) {
		t.Fatalf("got %v, %v and %v; want %v", links, control, err, syscall.EMFILE)
	}

	// The one that was free is free again.
	again, err := syscall.Dup(int(os.Stderr.Fd()))
	if err != nil {
		t.Fatal("the guest's copy stayed open:", err)
	}

	_ = syscall.Close(again)
}

// takeAllButOne lowers the limit of descriptors, and fills it up to one. The
// test's end gives everything back.
func takeAllButOne(t *testing.T) {
	t.Helper()

	var old syscall.Rlimit

	err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &old)
	if err != nil {
		t.Fatal(err)
	}

	low := old
	low.Cur = min(old.Cur, 256)

	var held []int

	t.Cleanup(func() {
		for _, descriptor := range held {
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

	// The newest one stays out of held, to give it back below.
	newest := -1

	for {
		descriptor, err := syscall.Dup(int(os.Stderr.Fd()))
		if errors.Is(err, syscall.EMFILE) {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		if newest >= 0 {
			held = append(held, newest)
		}

		newest = descriptor
	}

	err = syscall.Close(newest)
	if err != nil {
		t.Fatal("no descriptor was free:", err)
	}
}
