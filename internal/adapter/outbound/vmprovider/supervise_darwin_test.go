// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise private supervision.

import (
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Code-Hex/vz/v4"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

type fakeVM struct{ done, stopped atomic.Bool }

func (m *fakeVM) State() vz.VirtualMachineState {
	if m.done.Load() {
		return vz.VirtualMachineStateStopped
	}

	return vz.VirtualMachineStateRunning
}

func (m *fakeVM) Stop() error {
	m.stopped.Store(true)
	m.done.Store(true)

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
	machine     fakeVM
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

// superviseGuest supervises a guest with the published limit of 16 calls. It has
// no keepalive, because a frozen VM runs no timers. It answers an Exec once
// finish closes, and anything else at once.
func superviseGuest(t *testing.T, finish <-chan struct{}) *supervision {
	t.Helper()

	local, remote := net.Pipe()
	s := &supervision{conn: &freezer{Conn: remote}, stopping: newHalt(), done: make(chan error, 1)}

	var hostErr, guestErr error

	s.host, hostErr = rpc.New(local, false)
	s.guest, guestErr = rpc.New(s.conn, false)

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
	go func() { s.done <- supervise(&s.machine, s.host, s.stopping, 100*time.Millisecond, s) }()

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

	if log := s.log.String(); strings.Count(log, "doesn't answer") != 1 ||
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
		"the VM ends":              func(s *supervision) { s.machine.done.Store(true) },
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

			if err != nil || took > 5*time.Second || s.machine.State() != vz.VirtualMachineStateStopped {
				t.Fatalf("%v after %v: %s", err, took, s.log.String())
			}
		})
	}
}
