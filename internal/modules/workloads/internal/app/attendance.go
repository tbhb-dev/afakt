// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// attendanceInterval separates two looks at the attending clients.
const attendanceInterval = time.Second

// AttendanceStore reads the instances that a client waits for.
type AttendanceStore interface {
	// ListAttended returns, without a lock, every instance with an attending
	// client that hasn't ended and has no stop, in the order of their workloads' IDs.
	ListAttended(ctx context.Context) ([]domain.InstanceRecord, error)
}

// Attend says that the attending client of an instance is still there.
func (s *ReportService) Attend(instanceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.attendance.Heard(instanceID)
}

// StopAbandoned stops with TERM each instance whose attending client the server
// has heard nothing from for [domain.ClientSilence] at now.
func (s *ReportService) StopAbandoned(ctx context.Context, log *slog.Logger, now time.Time) error {
	open, err := s.store.ListAttended(ctx)
	if err != nil {
		return errors.Join(err)
	}

	s.mu.Lock()
	abandoned := s.attendance.Look(now, open)
	s.mu.Unlock()

	var failed []error

	for _, instance := range abandoned {
		log.InfoContext(ctx, "the client of an instance is gone, so it stops",
			"workload", instance.WorkloadID, "instance", instance.ID)

		failed = append(failed, s.StopInstance(ctx, instance.ProjectID, instance.WorkloadID,
			instance.ID, workloads.Terminate, workloads.DefaultTerminationGrace))
	}

	return errors.Join(failed...)
}

// WatchClients looks at the attending clients every second, until ctx ends or
// somebody calls the function that it returns, which also waits for the last
// look. Only a server with the lock on its database may call it.
func (s *ReportService) WatchClients(ctx context.Context, log *slog.Logger) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		ticker := time.NewTicker(attendanceInterval)
		defer ticker.Stop()

		// A failure is logged once for each change, and the next look tries again.
		var failure string

		for {
			err := s.StopAbandoned(ctx, log, time.Now())

			switch {
			case ctx.Err() != nil:
				return
			case err != nil && err.Error() != failure:
				failure = err.Error()
				log.WarnContext(
					ctx,
					"couldn't stop an instance without its client, and tries again",
					"error",
					err,
				)
			case err == nil && failure != "":
				failure = ""

				log.InfoContext(ctx, "looked after the clients of the instances again")
			}

			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	return func() {
		cancel()
		<-done
	}
}
