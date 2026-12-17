// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Heartbeat renews holder liveness without counting as workload activity.
func (s *Session) Heartbeat() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running() {
		return workload.ErrStopped
	}

	s.beat()

	return nil
}

// Extend moves an existing hard deadline by a positive interval.
func (s *Session) Extend(extension time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running() {
		return workload.ErrStopped
	}

	if extension <= 0 || s.hard.IsZero() {
		return workload.ErrUnsupported
	}

	s.hard = s.hard.Add(extension)
	s.schedule()

	return nil
}

func (s *Session) beat() {
	if s.limits.Heartbeat > 0 {
		s.orphan = time.Now().Add(s.limits.Heartbeat)
	}

	s.schedule()
}

func (s *Session) touch() {
	if s.idleTimeout > 0 {
		s.idle = time.Now().Add(s.idleTimeout)
		s.schedule()
	}
}

func (s *Session) deadline() time.Time {
	first := s.hard
	for _, deadline := range []time.Time{s.idle, s.orphan} {
		if !deadline.IsZero() && (first.IsZero() || deadline.Before(first)) {
			first = deadline
		}
	}

	return first
}

func (s *Session) running() bool {
	deadline := s.deadline()

	return s.lease.State == workload.Running && (deadline.IsZero() || time.Now().Before(deadline))
}

func (s *Session) schedule() {
	deadline := s.deadline()
	if deadline.IsZero() {
		return
	}

	if s.timer == nil {
		s.timer = time.AfterFunc(time.Until(deadline), s.expire)

		return
	}

	s.timer.Reset(time.Until(deadline))
}

func (s *Session) expire() {
	s.mu.Lock()
	if s.lease.State == workload.Terminated || time.Now().Before(s.deadline()) {
		s.mu.Unlock()

		return
	}

	_ = s.finish(context.Background(), workload.Expire)
}
