// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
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
	silent int           // How many adoptions still fail.
	takes  time.Duration // How long an adoption takes.
	// refusal is what a supervisor that has heard a later run answers.
	refusal error
}

func (f *supervisedFolder) Scan(context.Context) workloads.Folders {
	var (
		found    workloads.Folders
		instance workloads.Folder
	)

	instance.Dir, instance.WorkloadID = "folder", "workload"
	instance.InstanceID, instance.Reservation = loopInstanceID, 7
	instance.Held, instance.Claimed, instance.Marker = true, true, true
	// The server has asked for a stop.
	instance.Cause = &workloads.Cause{Reason: workloads.StoppedReason, At: time.Now(), Grace: 0}

	found.Instances = []workloads.Folder{instance}

	return found
}

func (f *supervisedFolder) Adopt(_ context.Context, _ workloads.Folder, run int64) error {
	f.note(fmt.Sprintf("adopt %d", run))
	time.Sleep(f.takes)
	f.note("adopted")

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.silent > 0 {
		f.silent--

		return errNotListening
	}

	return f.refusal
}

func (f *supervisedFolder) Stop(_ context.Context, _ workloads.Folder, run int64) error {
	f.note(fmt.Sprintf("stop %d", run))

	return f.refusal
}

func (f *supervisedFolder) Report(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	f.note(fmt.Sprintf("report %d", len(report.Instances)))

	return f.Sender.Report(ctx, report)
}

func (f *supervisedFolder) note(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// Safety: a new worker has taken over a running supervisor, once, before it asks
// anything else of it, also while no server has answered.
func TestNewWorkerAdoptsBeforeItsWorkStarts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		folders := new(supervisedFolder)
		folders.takes = 3 * time.Second
		reporter := serving().reporter()
		reporter.Folders = folders
		reporter.Serve = func(ctx context.Context, _ func(context.Context, Attachment)) {
			<-ctx.Done()
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		reporter.Run(ctx, slog.New(slog.DiscardHandler))

		want := []string{"adopt 7", "adopted", "stop 7"}
		if len(folders.calls) < len(want) || !slices.Equal(folders.calls[:len(want)], want) ||
			slices.Contains(folders.calls[1:], "adopt 7") {
			t.Errorf("calls = %v, want one adoption and then the stops", folders.calls)
		}
	})
}

// Safety: a new worker says its run to a supervisor before the server knows the
// run, and counts the instance. Liveness: it takes over a supervisor that didn't
// answer at first, once, and its stops name its run.
func TestNewWorkerAdoptsBeforeItReports(t *testing.T) {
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

				calls, adopt := folders.calls, "adopt 7"
				adoptions := len(slices.DeleteFunc(slices.Clone(calls), func(call string) bool {
					return call != adopt
				}))

				switch {
				case len(calls) == 0 || calls[0] != adopt || !slices.Contains(calls, "report 1"):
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

// Liveness: a supervisor that has heard a later run, as one has after a loss of
// worker.json, shows in the log with its workload, once, however often the worker
// tries to take it over and to stop it.
func TestARefusingSupervisorIsLoggedOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		folders := new(supervisedFolder)
		folders.refusal = fmt.Errorf("stop the instance: %w", workloads.ErrRunSuperseded)
		reporter := serving().reporter()
		reporter.Folders = folders
		reporter.Serve = func(ctx context.Context, _ func(context.Context, Attachment)) {
			<-ctx.Done()
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		var said bytes.Buffer

		reporter.Run(ctx, slog.New(slog.NewTextHandler(&said, nil)))

		tries := len(slices.DeleteFunc(slices.Clone(folders.calls), func(call string) bool {
			return call != "stop 7"
		}))
		log := said.String()

		if tries < 2 || strings.Count(log, "refuses this worker's stops") != 1 ||
			!strings.Contains(log, "workload=workload") ||
			strings.Contains(log, "not adopted") || strings.Contains(log, "not stopped") {
			t.Errorf("after %d stops, the log says:\n%s", tries, log)
		}
	})
}
