// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// stoppingFolder has one held instance with a stored cause, whose worker the server
// has removed, and records the run of each stop.
type stoppingFolder struct {
	noFolders

	runs []int64
}

func (f *stoppingFolder) Scan(context.Context) workloads.Folders {
	var (
		found    workloads.Folders
		instance workloads.Folder
	)

	instance.Dir, instance.Held, instance.Answer = "folder", true, domain.RemovedAnswer
	instance.Cause = &workloads.Cause{Reason: workloads.StoppedReason, At: time.Now(), Grace: 0}

	found.Instances = []workloads.Folder{instance}

	return found
}

func (f *stoppingFolder) Stop(_ context.Context, _ workloads.Folder, run int64) error {
	f.runs = append(f.runs, run)

	return nil
}

// Safety: each stop names the worker's run. Liveness: it needs no session with a
// server, as right after a restart while the server can't be reached.
func TestStopNeedsOnlyTheRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		folders := new(stoppingFolder)
		reporter := serving().reporter()
		reporter.Folders = folders
		reporter.Serve = func(ctx context.Context, _ func(context.Context, Attachment)) {
			<-ctx.Done()
		}

		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()

		reporter.Run(ctx, slog.New(slog.DiscardHandler))

		other := func(run int64) bool { return run != 7 }
		if len(folders.runs) == 0 || slices.ContainsFunc(folders.runs, other) {
			t.Errorf("stops named the runs %v, want run 7", folders.runs)
		}
	})
}
