// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise private supervision.

import (
	"context"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

type fakeVM struct {
	exited  chan workload.VMExit
	once    sync.Once
	stopped atomic.Bool
}

func newFakeVM() *fakeVM {
	return &fakeVM{exited: make(chan workload.VMExit, 1)}
}

func (*fakeVM) Guest() net.Listener              { return nil }
func (m *fakeVM) Exited() <-chan workload.VMExit { return m.exited }

func (m *fakeVM) end(exit workload.VMExit) {
	m.once.Do(func() {
		m.stopped.Store(true)
		m.exited <- exit
	})
}

func (m *fakeVM) Destroy(context.Context) error {
	m.end(workload.VMExit{Status: 0, Reason: workload.VMStopped})

	return nil
}

// freezer is the guest's end of the connection. While frozen, the guest neither
// reads nor writes, as when its VM doesn't run.
type freezer struct {
	net.Conn

	frozen sync.RWMutex
}

func (f *freezer) Read(data []byte) (int, error) {
	count, err := f.Conn.Read(data)
	f.frozen.RLock()
	defer f.frozen.RUnlock()

	return count, err //nolint:wrapcheck // The transport compares io.EOF itself.
}

func (f *freezer) Write(data []byte) (int, error) {
	f.frozen.RLock()
	defer f.frozen.RUnlock()

	return f.Conn.Write(data) //nolint:wrapcheck // As above.
}

type supervision struct {
	host, guest rpc.Session
	conn        *freezer
	machine     *fakeVM
	stopping    *halt
	done        chan error
	mu          sync.Mutex
	log         strings.Builder
}

func (s *supervision) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.log.Write(data) //nolint:wrapcheck // It never fails.
}

func (s *supervision) logs() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.log.String()
}

// superviseGuest supervises a guest with the published limit of 16 calls. It
// answers an Exec once finish closes, and anything else at once.
func superviseGuest(t *testing.T, finish <-chan struct{}) *supervision {
	t.Helper()

	local, remote := net.Pipe()
	s := &supervision{
		conn:     &freezer{Conn: remote},
		machine:  newFakeVM(),
		stopping: newHalt(),
		done:     make(chan error, 1),
	}

	var hostErr, guestErr error

	s.host, hostErr = rpc.New(local, false)

	// A paused VM runs no timers, so this guest runs no keepalive.
	config := yamux.DefaultConfig()
	config.EnableKeepAlive, config.LogOutput = false, io.Discard
	s.guest.Session, guestErr = yamux.Client(s.conn, config)

	if hostErr != nil || guestErr != nil {
		t.Fatal(hostErr, guestErr)
	}

	t.Cleanup(func() { _ = s.host.Close(); _ = s.guest.Close() })

	go func() {
		_ = s.guest.Serve(func(_ net.Conn, operation string, _ rpc.Request) error {
			if operation == "Exec" {
				<-finish
			}

			return nil
		})
	}()
	go func() { s.done <- supervise(s.machine, s.host, s.stopping, 100*time.Millisecond, s) }()

	return s
}

// call opens a call, which the host session must allow.
func (s *supervision) call(t *testing.T, operation string) net.Conn {
	t.Helper()

	var empty rpc.Request

	conn, err := s.host.Call(operation, empty, time.Hour)
	if err != nil || conn == nil {
		t.Fatal(err)
	}

	return conn
}

func (s *supervision) running(t *testing.T) {
	t.Helper()

	if len(s.done) != 0 || s.machine.stopped.Load() {
		t.Fatal("supervision ended the workload")
	}
}

const slotsForTest = 16

// A guest that pauses for 30 seconds keeps running, and so does its command,
// though a new command connects during the pause. A refused 17th call ends
// nothing either. The log reports the silence once each way.
func TestSupervisePausedGuest(t *testing.T) {
	t.Parallel()

	finish := make(chan struct{})
	s := superviseGuest(t, finish)

	var calls []net.Conn
	for range slotsForTest {
		calls = append(calls, s.call(t, "Exec"))
	}

	_, err := rpc.Read(s.call(t, "Health")) // The guest has no 17th slot.
	if err == nil {
		t.Fatal("the guest took a 17th call")
	}

	s.conn.frozen.Lock()

	var empty rpc.Request

	connected := make(chan struct{})

	go func() { // It can fail: the pipe to a frozen guest holds nothing.
		defer close(connected)

		conn, err := s.host.Call("Health", empty, time.Second)
		if err == nil {
			_ = conn.Close()
		}
	}()

	time.Sleep(30 * time.Second)
	s.running(t)
	s.conn.frozen.Unlock()
	<-connected
	time.Sleep(time.Second)
	close(finish)

	answered := 0

	for _, conn := range calls {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))

		frame, err := rpc.Read(conn)
		if err == nil && frame.Kind == doneFrame {
			answered++
		}
	}

	s.running(t)
	s.stopping.request(true, discard())

	if <-s.done != nil || answered != slotsForTest {
		t.Fatalf("%d of %d calls answered", answered, slotsForTest)
	}

	if log := s.logs(); strings.Count(log, "doesn't answer") != 1 ||
		strings.Count(log, "answers again") != 1 {
		t.Fatal(log)
	}
}

// discard is a client that reads and drops a stop's reply.
func discard() net.Conn {
	local, remote := net.Pipe()
	go func() { _, _ = io.Copy(io.Discard, remote) }()

	return local
}

// Supervision ends for each of its reasons. A stuck guest is gone within 5
// seconds of a request.
func TestSuperviseEnds(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*supervision){
		"kill a stuck guest": func(s *supervision) {
			s.conn.frozen.Lock()
			s.stopping.request(true, discard())
		},
		"shut down a stuck guest": func(s *supervision) {
			s.conn.frozen.Lock()

			go s.stopping.request(false, discard())
		},
		"the guest closes its end": func(s *supervision) { _ = s.guest.Close() },
		"the VM ends": func(s *supervision) {
			s.machine.end(workload.VMExit{Status: 0, Reason: workload.VMStopped})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := superviseGuest(t, nil)
			start := time.Now()

			end(s)

			err := <-s.done
			took := time.Since(start)
			_ = s.host.Close() // Free a frozen guest's end.

			if strings.Contains(name, "stuck") {
				s.conn.frozen.Unlock()
			}

			if err != nil || took > 5*time.Second || !s.machine.stopped.Load() {
				t.Fatalf("%v after %v: %s", err, took, s.logs())
			}
		})
	}
}

// Abandoned stream opens return on client hangup or after limit instead of
// blocking behind a silent guest's full open backlog, and late streams close
// unused once the guest answers again.
func TestBridgeDropsAbandonedOpens(t *testing.T) {
	t.Parallel()

	s := superviseGuest(t, nil)
	s.conn.frozen.Lock()

	// Fill yamux's 16 inflight stream opens so further Open calls block.
	// Use a buffered net.Conn pair via Unix sockets isn't needed: unbuffered
	// net.Pipe blocks the 1st Write, so drive opens in goroutines and wait.
	opens := make(chan struct{}, maxOpens)

	var finished, filling sync.WaitGroup
	for range maxOpens + 1 {
		filling.Go(func() {
			remote, openErr := s.host.Open()
			if openErr == nil {
				_ = remote.Close()
			}
		})
	}

	time.Sleep(100 * time.Millisecond)

	const (
		hungUpCount = 24
		shortLimit  = 200 * time.Millisecond
	)

	// bridged returns the client's end of a bridge that waits at most limit.
	bridged := func(limit time.Duration) net.Conn {
		client, server := unixPair(t)

		finished.Go(func() {
			defer func() { _ = server.Close() }()

			bridge(server, s.host, opens, limit)
		})

		return client
	}

	// Hang up 24 clients while sending a frame before closing, mirroring exec.
	for range hungUpCount {
		client := bridged(5 * time.Second)
		_, _ = client.Write([]byte("pending-frame"))
		_ = client.Close()
	}

	// Leave one client open past the limit.
	waiter := bridged(shortLimit)
	t.Cleanup(func() { _ = waiter.Close() })

	done := make(chan struct{})
	go func() { finished.Wait(); close(done) }()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		s.conn.frozen.Unlock()
		t.Fatal("abandoned bridge calls stayed blocked")
	}

	s.conn.frozen.Unlock()
	filling.Wait()

	// Late streams hold the guest's 16 slots until both ends close them.
	for start := time.Now(); len(opens) > 0 || s.host.NumStreams() > 0; {
		if time.Since(start) > 5*time.Second {
			t.Fatalf("%d streams never closed", s.host.NumStreams())
		}

		time.Sleep(10 * time.Millisecond)
	}

	frame, err := rpc.Read(s.call(t, "Health"))
	if err != nil || frame.Kind != doneFrame {
		t.Fatalf("health after thaw: %v, %v", frame, err)
	}

	s.stopping.request(true, discard())
	<-s.done
}

// unixPair returns two connected Unix sockets, which report a hangup.
func unixPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	var ends [2]net.Conn

	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "socket")
		ends[i], err = net.FileConn(file) // It takes a copy of the descriptor.
		_ = file.Close()

		if err != nil {
			t.Fatal(err)
		}
	}

	return ends[0], ends[1]
}
