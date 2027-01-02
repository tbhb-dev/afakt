// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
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

// limitFolder has one held instance, whose stops don't return before release
// closes, and keeps the reason of each.
type limitFolder struct {
	noFolders

	instance workloads.Folder
	release  chan struct{}

	mu     sync.Mutex
	causes []workloads.Cause
}

func (f *limitFolder) Scan(context.Context) workloads.Folders {
	var found workloads.Folders

	found.Instances = []workloads.Folder{f.instance}

	return found
}

func (f *limitFolder) Stop(_ context.Context, instance workloads.Folder, _ int64) error {
	f.mu.Lock()
	f.causes = append(f.causes, *instance.Cause)
	f.mu.Unlock()

	<-f.release

	return nil
}

var errStored = errors.New("a reason would be stored")

// Cause fails, because no case here may store a reason: it would change the
// recorded outcome of an instance.
func (f *limitFolder) Cause(context.Context, workloads.Folder, workloads.Cause) error {
	return errStored
}

// askedCase is a stop that comes to an instance whose supervisor still runs.
type askedCase struct {
	// reason is the stored one, whose stop goes on. Empty means that the command
	// ended by itself, which stores none.
	reason, answer string
	stops          []workloads.Stop
	// grace is that of the asked stop. Zero means that there's none.
	grace time.Duration
}

// Safety: a stop that somebody asks for reaches the supervisor with its own grace
// after the limit of an instance, whose stored reason stays, while the limit's
// stop still goes on. It also does while the supervisor collects the patch of a
// command that ended by itself. No other answer of the server does.
func TestAskedStopOfARunningSupervisor(t *testing.T) {
	t.Parallel()

	const deadline, expired = workloads.DeadlineReason, workloads.ExpiredReason

	stop := func(reservation int64, unknown bool) []workloads.Stop {
		return []workloads.Stop{{
			InstanceID: "instance", Reservation: reservation, Number: 1,
			Reason: domain.RequestedStop, Grace: time.Second, Unknown: unknown,
		}}
	}

	for name, test := range map[string]askedCase{
		"nobody asks":            {deadline, "", nil, 0},
		"a deadline":             {deadline, "", stop(1, false), time.Second},
		"a time to live":         {expired, "", stop(1, false), time.Second},
		"another reservation":    {deadline, "", stop(2, false), 0},
		"an unknown instance":    {deadline, "", stop(1, true), 0},
		"not a limit":            {workloads.StoppedReason, "", stop(1, false), 0},
		"a removal of the owner": {deadline, domain.RemovedAnswer, nil, 10 * time.Second},
		"its own end":            {"", "", stop(1, false), time.Second},
		"its own end, no asker":  {"", "", stop(1, true), 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test.run)
		})
	}
}

func (test askedCase) run(t *testing.T) {
	folders := new(limitFolder)
	folders.release = make(chan struct{})
	folders.instance.Dir, folders.instance.InstanceID = "limited", "instance"
	folders.instance.Reservation, folders.instance.Held = 1, true
	folders.instance.Answer = test.answer

	var want []workloads.Cause

	if test.reason == "" {
		folders.instance.ExitCode = new(int)
	} else {
		folders.instance.Cause = &workloads.Cause{
			Reason: test.reason, At: time.Now(), Grace: workloads.DefaultTerminationGrace,
		}
		want = append(want, *folders.instance.Cause)
	}

	loop := new(delivery)
	loop.Folders, loop.taken, loop.log = folders, new(taken), slog.New(slog.DiscardHandler)

	loop.pass(t.Context(), nil)
	synctest.Wait()

	err := loop.heed(t.Context(), loop.log, test.stops)

	loop.pass(t.Context(), nil)
	synctest.Wait()
	close(folders.release)
	loop.work.wait()

	if test.grace != 0 {
		// No time passes in the bubble.
		want = append(want, workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(), Grace: test.grace,
		})
	}

	// The two stops go beside each other, so their order says nothing.
	byReason := func(a, b workloads.Cause) int { return strings.Compare(a.Reason, b.Reason) }
	slices.SortFunc(want, byReason)
	slices.SortFunc(folders.causes, byReason)

	if err != nil || !slices.Equal(folders.causes, want) {
		t.Errorf("stops %v, %v; want %v", folders.causes, err, want)
	}
}
