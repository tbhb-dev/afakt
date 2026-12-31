// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var errNotListening = errors.New("the supervisor doesn't listen yet")

// supervisedFolder has one instance whose supervisor still runs, and notes in order what
// the worker asks of it and when it reports.
type supervisedFolder struct {
	noFolders
	Sender

	mu     sync.Mutex
	calls  []string
	silent int // How many adoptions still fail.
}

func (r *supervisedFolder) Scan(context.Context) workloads.Folders {
	var found workloads.Folders

	var instance workloads.Folder

	instance.Dir, instance.WorkloadID = "folder", "workload"
	instance.InstanceID, instance.Reservation = loopInstanceID, 7
	instance.Held, instance.Claimed, instance.Marker = true, true, true
	// The server has asked for a stop.
	instance.Cause = &workloads.Cause{Reason: workloads.StoppedReason, At: time.Now(), Grace: 0}

	found.Instances = []workloads.Folder{instance}

	return found
}

func (r *supervisedFolder) Adopt(
	_ context.Context, _ workloads.Folder, worker workloads.Claim,
) error {
	r.note(fmt.Sprintf("adopt %d", worker.Run))

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.silent > 0 {
		r.silent--

		return errNotListening
	}

	return nil
}

func (r *supervisedFolder) Stop(
	_ context.Context, _ workloads.Folder, worker workloads.Claim,
) error {
	r.note(fmt.Sprintf("stop %d", worker.Run))

	return nil
}

func (r *supervisedFolder) Report(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	r.note(fmt.Sprintf("report %d", len(report.Instances)))

	return r.Sender.Report(ctx, report)
}

func (r *supervisedFolder) note(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls = append(r.calls, call)
}

// Safety: a new worker says its run to a supervisor before the server knows the
// run, and counts the instance. Liveness: it takes over a supervisor that didn't
// answer at first, once, and its stops name its run.
func TestNewWorkerAdoptsTheSupervisor(t *testing.T) {
	t.Parallel()

	for name, silent := range map[string]int{"a supervisor that listens": 0, "one that's late": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				accepted := answer{after: time.Second, err: nil}
				host := serving(accepted, accepted, accepted)
				folders := new(supervisedFolder)
				folders.silent = silent
				reporter := host.reporter()
				folders.Sender = reporter.Sender
				reporter.Folders, reporter.Sender = folders, folders
				host.start = time.Now()

				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()

				reporter.Run(ctx, slog.New(slog.DiscardHandler))

				calls := folders.calls
				first := slices.Index(calls, "report 1")
				adoptions := len(slices.DeleteFunc(slices.Clone(calls), func(call string) bool {
					return call != "adopt 7"
				}))

				switch {
				case len(calls) == 0 || calls[0] != "adopt 7" || first < 1:
					t.Errorf("the report came before the adoption: %v", calls)
				case adoptions != silent+1:
					t.Errorf("%d adoptions, want %d: %v", adoptions, silent+1, calls)
				case !slices.Contains(calls, "stop 7"):
					t.Errorf("no stop in the name of the run: %v", calls)
				}
			})
		})
	}
}
