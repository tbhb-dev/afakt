// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What the tests ask of the built proxy and of its stand-in, about the sandbox.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// seccompFilters counts the seccomp filters of a process. Only Linux says so, in procfs.
func seccompFilters(process string) (int, error) {
	status, err := fs.ReadFile(os.DirFS("/proc"), process+"/status")
	if err != nil {
		return 0, fmt.Errorf("read the process's status: %w", err)
	}

	_, after, _ := strings.Cut(string(status), "Seccomp_filters:")
	line, _, _ := strings.Cut(after, "\n")

	count, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		return 0, fmt.Errorf("count the seccomp filters: %w", err)
	}

	return count, nil
}

// verifyShutIn is the safety property that the built program applies its sandbox: it has one seccomp filter more than
// this process. It may run outside the test's own goroutine.
func verifyShutIn(t *testing.T, pid int) {
	t.Helper()

	_, err := os.Stat("/proc/self/status")
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	own, ownErr := seccompFilters("self")
	proxy, proxyErr := seccompFilters(strconv.Itoa(pid))

	err = errors.Join(ownErr, proxyErr)
	if err != nil || proxy <= own {
		t.Errorf("the proxy has %d seccomp filters, and this process %d: %v", proxy, own, err)
	}
}

// processOf is the process that runs the program at path, or 0 where the system has no procfs to ask.
func processOf(t *testing.T, path string) int {
	t.Helper()

	processes := os.DirFS("/proc")

	entries, err := fs.ReadDir(processes, ".")
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}

	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		line, err := fs.ReadFile(processes, entry.Name()+"/cmdline")
		if err == nil && string(line) == path+"\x00" {
			return pid
		}
	}

	t.Errorf("no process runs %s", path)

	return 0
}

// Safety: the built proxy is shut in before it gets a value, and the values are there before the machine boots.
func TestTheProxyIsShutInBeforeTheValuesAndTheMachine(t *testing.T) {
	t.Parallel()

	// A name of its own, which tells this test's proxy from the others.
	var path string

	ctx, fixture := newWorld(t, func(t *testing.T, dir string) string {
		t.Helper()

		path = filepath.Join(dir, "proxy-of-its-own")

		err := os.Symlink(realProxy(t, dir), path)
		if err != nil {
			t.Fatal(err)
		}

		return path
	})

	var (
		guard sync.Mutex
		order []string
	)

	note := func(step string) {
		if pid := processOf(t, path); pid != 0 {
			verifyShutIn(t, pid)
		}

		guard.Lock()
		defer guard.Unlock()

		order = append(order, step)
	}
	fixture.valuesAsked = func() { note("values") }
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Machine = func(context.Context) (net.Listener, error) {
		note("boot")

		return fixture.port, nil
	}

	booted, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || booted == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(booted.Close)

	guard.Lock()
	defer guard.Unlock()

	if !slices.Equal(order, []string{"values", "boot"}) {
		t.Errorf("the start went %q", order)
	}
}

// Safety: a sandbox that the system refuses fails the start before any machine boots, and no value is asked for.
func TestARefusedSandboxBootsNoMachine(t *testing.T) {
	t.Parallel()

	ctx, fixture := newBrokenWorld(t, noSandbox)

	var asked, boots atomic.Int32

	fixture.valuesAsked = func() { asked.Add(1) }
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Machine = func(context.Context) (net.Listener, error) {
		boots.Add(1)

		return fixture.port, nil
	}

	session, err := fixture.supervisor.Supervise(ctx, instance)
	if session != nil || !errors.Is(err, errNotShutIn) || ctx.Err() != nil {
		t.Fatalf("got %v", err)
	}

	if asked.Load() != 0 || boots.Load() != 0 {
		t.Errorf("%d requests for values and %d boots", asked.Load(), boots.Load())
	}

	log, err := os.ReadFile(filepath.Join(fixture.dir, "proxy.log"))
	if err != nil || !strings.Contains(string(log), errFixtureSandbox.Error()) {
		t.Errorf("the log has %q and %v", log, err)
	}
}

var errNoBoot = errors.New("the machine doesn't boot")

// A machine that doesn't boot fails the start, after the proxy is shut in.
func TestAMachineThatDoesNotBoot(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Machine = func(context.Context) (net.Listener, error) { return nil, errNoBoot }

	session, err := fixture.supervisor.Supervise(ctx, instance)
	if session != nil || !errors.Is(err, errNoBoot) {
		t.Errorf("got %v", err)
	}
}

// Liveness: a proxy that never says that it's shut in doesn't hold the start. Safety: nothing else counts as saying so.
func TestAwaitShutIn(t *testing.T) {
	t.Parallel()

	silent, to := io.Pipe()

	t.Cleanup(func() { _ = to.Close() })

	late := make(chan time.Time, 1)
	late <- time.Time{}

	err := awaitShutIn(silent, late)
	if !errors.Is(err, errSilent) || !errors.Is(err, errNotShutIn) {
		t.Errorf("a silent proxy: got %v", err)
	}

	for said, want := range map[string]error{
		handover.Ready: nil,
		"other\n":      errNotReady,
		"read":         io.ErrUnexpectedEOF,
		"":             io.EOF,
	} {
		err := awaitShutIn(strings.NewReader(said), nil)
		if !errors.Is(err, want) || (want != nil && !errors.Is(err, errNotShutIn)) {
			t.Errorf("%q: got %v", said, err)
		}
	}
}

// A proxy whose program isn't there, or that can't be given its document, fails the start.
func TestNoProxyToHandOverTo(t *testing.T) {
	t.Parallel()

	var document handover.Document

	gone, input := io.Pipe()
	_ = gone.Close()

	err := greet(input, strings.NewReader(handover.Ready), document)
	if !errors.Is(err, errHandover) {
		t.Errorf("an input that's closed: got %v", err)
	}

	guests, child, err := proxyproc.SocketPair()
	if err != nil {
		t.Fatal(err)
	}

	servers, serversChild, err := proxyproc.SocketPair()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = guests.Close()
		_ = servers.Close()
	})

	missing := filepath.Join(t.TempDir(), "no-proxy")

	proxy, err := startProxy(t.Context(), missing, io.Discard, child, serversChild, document)
	if proxy != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a program that isn't there: got %v", err)
	}
}

// inherited takes the supervisor's three connections. A stand-in that gives them to the module isn't shut in, so it
// can dial a site on loopback.
func inherited() (net.Listener, net.Listener, net.Conn, error) {
	guests, err := inheritedListener(handover.GuestsDescriptor, "guests")
	if err != nil {
		return nil, nil, nil, err
	}

	servers, err := inheritedListener(handover.ServersDescriptor, "servers")
	if err != nil {
		return nil, nil, nil, err
	}

	control, err := sockets.Inherited(handover.ControlDescriptor, "supervisor")

	return guests, servers, control, err
}

// inheritedListener gives the connections that come over the socket at descriptor.
func inheritedListener(descriptor uintptr, name string) (net.Listener, error) {
	passed, err := sockets.Inherited(descriptor, name)
	if err != nil {
		return nil, err
	}

	return sockets.Passed(passed)
}

type fixtureDialer struct{ address string }

// Dial is as [connections.Dialer] says.
func (d fixtureDialer) Dial(
	ctx context.Context,
	name string,
	port uint16,
) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	if name != "api.github.com" || port != 443 {
		return nil, errFixtureSite
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", d.address)
	if err != nil {
		return nil, fmt.Errorf("dial the test site: %w", err)
	}

	if tcp, ok := conn.(*net.TCPConn); ok {
		return tcp, nil
	}

	_ = conn.Close()

	return nil, errFixtureConnection
}
