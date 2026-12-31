// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// waited is an instance with an attending client, claimed by a worker that
// reported at reported.
func waited(id string, reported time.Time) domain.InstanceRecord {
	var instance domain.InstanceRecord

	instance.ID, instance.State = id, workloads.InstanceClaimed
	instance.WorkerReportedAt = reported

	return instance
}

func ids(instances []domain.InstanceRecord) []string {
	list := make([]string, 0, len(instances))
	for _, instance := range instances {
		list = append(list, instance.ID)
	}

	return list
}

// attendanceModel is what the rules of the count say about one instance.
type attendanceModel struct {
	now       time.Time
	connected bool
	// silent is the time that counts since the client was last heard.
	silent time.Duration
}

// Safety: the server never stops an instance before it has heard nothing from its
// client for 30 s of time with a connection to the worker, counted anew after a
// sleep. Liveness: it stops one that has been silent that long at the next look.
func TestAttendanceProperties(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var attendance domain.Attendance

		model := attendanceModel{now: now(), connected: true, silent: 0}
		reported := model.now

		attendance.Look(model.now, []domain.InstanceRecord{waited("a", reported)})

		look := func(gap time.Duration, counts bool) {
			model.now = model.now.Add(gap)
			if model.connected {
				reported = model.now
			} else {
				reported = model.now.Add(-time.Hour)
			}

			switch {
			case !counts:
				model.silent = 0
			case model.connected:
				model.silent += gap
			}

			got := attendance.Look(model.now, []domain.InstanceRecord{waited("a", reported)})
			if abandoned := len(got) == 1; abandoned != (model.silent >= domain.ClientSilence) {
				run.Fatalf("abandoned %t after %s of silence", abandoned, model.silent)
			}
		}

		run.Repeat(map[string]func(*rapid.T){
			"look": func(run *rapid.T) {
				gap := time.Duration(rapid.IntRange(1, 5).Draw(run, "seconds")) * time.Second
				look(gap, true)
			},
			"the computer sleeps": func(run *rapid.T) {
				gap := time.Duration(rapid.IntRange(6, 3600).Draw(run, "asleep")) * time.Second
				look(gap, false)
			},
			"the clock goes back": func(*rapid.T) { look(-time.Minute, false) },
			"the client asks": func(*rapid.T) {
				attendance.Heard("a")

				model.silent = 0

				look(time.Second, false)
			},
			"the worker's connection changes": func(*rapid.T) { model.connected = !model.connected },
		})
	})
}

func TestAttendanceStopsASilentClient(t *testing.T) {
	t.Parallel()

	var attendance domain.Attendance

	moment := now()
	waiting := waited("queued", time.Time{})
	waiting.State = workloads.InstanceWaiting

	for range 30 {
		got := attendance.Look(moment, []domain.InstanceRecord{waited("running", moment), waiting})
		if len(got) != 0 {
			t.Fatalf("stopped early: %q", ids(got))
		}

		moment = moment.Add(time.Second)
	}

	got := attendance.Look(moment, []domain.InstanceRecord{waited("running", moment), waiting})
	if !slices.Equal(ids(got), []string{"running", "queued"}) {
		t.Errorf("after 30 s: %q", ids(got))
	}

	// A server that has started again counts anew.
	var again domain.Attendance
	if got := again.Look(
		moment,
		[]domain.InstanceRecord{waited("running", moment)},
	); len(
		got,
	) != 0 {
		t.Errorf("after a restart: %q", ids(got))
	}

	// A reserved instance of a worker that's gone doesn't count.
	gone := waited("abandoned", moment.Add(-time.Hour))
	gone.State = workloads.InstanceReserved

	for range 40 {
		moment = moment.Add(time.Second)

		if got := again.Look(moment, []domain.InstanceRecord{gone}); len(got) != 0 {
			t.Fatalf("without a connection: %q", ids(got))
		}
	}
}
