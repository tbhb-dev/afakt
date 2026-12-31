// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// ClientSilence is how long the server hears nothing from an attending client
// before it stops the instance.
const ClientSilence = 30 * time.Second

const (
	// connectedFor is how old a worker's last report may be while the server
	// still counts itself as connected to that worker. Reports are at most ten
	// seconds apart.
	connectedFor = 15 * time.Second
	// sleptAfter is a gap between two looks that only a computer that slept, or a
	// server that didn't run, leaves.
	sleptAfter = 5 * time.Second
)

// Attendance counts for each instance with an attending client how long the
// server has heard nothing from that client. Its zero value holds nothing, so
// that a server that has started again counts anew.
type Attendance struct {
	silent map[string]time.Duration
	looked time.Time
}

// Heard starts the count of an instance anew.
func (a *Attendance) Heard(id string) { delete(a.silent, id) }

// Look adds the time since the look before to each instance whose worker is
// connected, and returns those whose client has been silent for
// [ClientSilence]. open has every instance with an attending client that nobody
// has ended or stopped. An instance without a worker yet counts too. After a
// computer's sleep, every count starts anew.
func (a *Attendance) Look(now time.Time, open []InstanceRecord) []InstanceRecord {
	// The monotonic clock stands still during a sleep, so this reads the wall clock.
	gap := now.Round(0).Sub(a.looked.Round(0))
	if a.looked.IsZero() || gap < 0 || gap > sleptAfter {
		gap, a.silent = 0, nil
	}

	a.looked = now

	var abandoned []InstanceRecord

	silent := make(map[string]time.Duration, len(open))

	for _, instance := range open {
		count := a.silent[instance.ID]
		if connected(instance, now) {
			count += gap
		}

		silent[instance.ID] = count
		if count >= ClientSilence {
			abandoned = append(abandoned, instance)
		}
	}

	a.silent = silent

	return abandoned
}

// connected says whether the server has a connection to the worker of an
// instance that has one.
func connected(instance InstanceRecord, now time.Time) bool {
	return instance.State != workloads.InstanceClaimed &&
		instance.State != workloads.InstanceReserved ||
		now.Sub(instance.WorkerReportedAt) <= connectedFor
}
