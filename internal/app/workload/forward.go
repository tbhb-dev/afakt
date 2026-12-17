// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Observe records guest events without granting access.
func (s *Session) Observe(event workload.PortEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running() {
		return
	}

	switch observation := event.(type) {
	case workload.PortListening:
		if _, ok := s.ports[observation.Port]; !ok {
			s.ports[observation.Port] = workload.ExposedPort{
				Port:       observation.Port,
				Authorized: false,
				Source:     workload.Discovered,
			}
		}
	case workload.PortClosed:
		delete(s.ports, observation.Port)
	}
}

// Authorize explicitly permits a known listener.
func (s *Session) Authorize(number uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.ports[number]
	if !ok || !s.running() {
		return workload.ErrStopped
	}

	entry.Authorized = true
	s.ports[number] = entry

	return nil
}

// Forward tracks one guest connection until shutdown, idle expiry or Close.
type Forward struct {
	net.Conn

	Generation uint64
	owner      *Session
	timer      *time.Timer
	last       time.Time
	once       sync.Once
}

// ErrLimited indicates exhausted stream capacity or open rate.
const ErrLimited workload.Error = "forward limit reached"

func (s *Session) reserve(number uint16, interactive bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running() || !s.ports[number].Authorized {
		return workload.ErrStopped
	}

	capStreams := s.limits.Streams
	if !interactive {
		capStreams -= s.limits.Reserved
	}

	now := time.Now()
	for len(s.opens) > 0 && now.Sub(s.opens[0]) >= time.Second {
		s.opens = s.opens[1:]
	}

	if len(s.forwards)+s.pending >= capStreams || len(s.opens) >= s.limits.PerSecond {
		return ErrLimited
	}

	s.opens = append(s.opens, now)
	s.pending++

	return nil
}

// Open reserves capacity before dialing without holding a lock across guest I/O.
func (s *Session) Open(ctx context.Context, number uint16, interactive bool) (*Forward, error) {
	err := s.reserve(number, interactive)
	if err != nil {
		return nil, err
	}

	child, cancel := s.bind(ctx)
	defer cancel()

	conn, err := s.guest.Dial(child, number)
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pending--

	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	if !s.running() || !s.ports[number].Authorized {
		_ = conn.Close()

		return nil, workload.ErrStopped
	}

	forward := &Forward{
		once:       sync.Once{},
		timer:      nil,
		Conn:       conn,
		Generation: s.lease.Generation,
		owner:      s,
		last:       time.Now(),
	}
	s.forwards[forward] = true
	s.touch()

	if s.limits.ProxyIdle > 0 {
		forward.timer = time.AfterFunc(s.limits.ProxyIdle, forward.expire)
	}

	return forward, nil
}

func (f *Forward) Read(buf []byte) (int, error) {
	n, err := f.Conn.Read(buf)
	f.activity(n)

	return n, err //nolint:wrapcheck // Preserve net.Conn errors including io.EOF.
}

func (f *Forward) Write(buf []byte) (int, error) {
	n, err := f.Conn.Write(buf)
	f.activity(n)

	return n, err //nolint:wrapcheck // Preserve net.Conn errors including io.EOF.
}

// Close releases a stream slot exactly once.
func (f *Forward) Close() error {
	var err error

	f.once.Do(func() {
		owner := f.owner
		owner.mu.Lock()
		delete(owner.forwards, f)

		if f.timer != nil {
			f.timer.Stop()
		}
		owner.mu.Unlock()

		err = f.Conn.Close()
	})

	return errors.Join(err)
}

func (f *Forward) expire() {
	owner := f.owner
	owner.mu.Lock()

	remaining := owner.limits.ProxyIdle - time.Since(f.last)
	if remaining > 0 && owner.forwards[f] {
		f.timer.Reset(remaining)
		owner.mu.Unlock()

		return
	}
	owner.mu.Unlock()

	_ = f.Close()
}

func (f *Forward) activity(n int) {
	if n == 0 {
		return
	}

	owner := f.owner
	owner.mu.Lock()
	defer owner.mu.Unlock()

	if owner.forwards[f] && owner.running() {
		f.last = time.Now()

		owner.touch()
	}
}

// WatchPorts records listener changes until the caller or lease cancels the watch.
func (s *Session) WatchPorts(ctx context.Context) error {
	child, cancel := s.bind(ctx)
	defer cancel()

	events, err := s.guest.WatchPorts(child)
	if err != nil {
		return fmt.Errorf("watch ports: %w", err)
	}

	for event := range events {
		s.Observe(event)
	}

	return nil
}
