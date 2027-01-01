// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// stoppingFolder has one held instance with a stored cause, and records each worker
// that asks to stop it.
type stoppingFolder struct {
	noFolders

	mu     sync.Mutex
	answer string
	stops  []workloads.Claim
}

func (f *stoppingFolder) Scan(context.Context) workloads.Folders {
	var (
		found    workloads.Folders
		instance workloads.Folder
	)

	instance.Dir, instance.WorkloadID = "folder", "workload"
	instance.InstanceID, instance.Reservation = loopInstanceID, 7
	instance.Held, instance.Claimed, instance.Marker = true, true, true
	instance.Answer = f.answer
	instance.Cause = &workloads.Cause{Reason: workloads.StoppedReason, At: time.Now(), Grace: 0}

	found.Instances = []workloads.Folder{instance}

	return found
}

func (f *stoppingFolder) Stop(
	_ context.Context, _ workloads.Folder, worker workloads.Claim,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stops = append(f.stops, worker)

	return nil
}

func (f *stoppingFolder) stopped() []workloads.Claim {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]workloads.Claim(nil), f.stops...)
}

// Safety: every stop a worker sends names this worker and its run, also before the
// server accepts a report and after the server removes the worker.
func TestStopNamesWorkerAndRun(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		reportErr error
		answer    string
	}{
		"before a report": {reportErr: errAway, answer: ""},
		"after removal":   {reportErr: workloads.ErrRemoved, answer: domain.RemovedAnswer},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				folders := new(stoppingFolder)
				folders.answer = test.answer
				host := serving(answer{after: 0, err: test.reportErr})
				reporter := host.reporter()
				reporter.Folders = folders
				host.start = time.Now()

				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()

				reporter.Run(ctx, slog.New(slog.DiscardHandler))

				got := folders.stopped()
				if len(got) == 0 {
					t.Fatal("no stop was sent")
				}

				for _, sender := range got {
					if sender.WorkerID != workerID || sender.Run != 7 {
						t.Errorf("stop named %+v, want worker %q run 7", sender, workerID)
					}
				}
			})
		})
	}
}

// Safety: a worker without its identity sends no stop.
func TestStopWaitsForWorkerIdentity(t *testing.T) {
	t.Parallel()

	folders := new(stoppingFolder)

	var loop delivery

	loop.Folders, loop.log = folders, slog.New(slog.DiscardHandler)

	loop.halt(t.Context(), folders.Scan(t.Context()).Instances[0])
	loop.work.wait()

	if len(folders.stopped()) != 0 {
		t.Fatalf("stopped without a worker identity: %+v", folders.stopped())
	}
}
