// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const doomedWorkload = "workload-0"

// deleting is the worker's folders, which remember what was deleted.
type deleting struct {
	*disks

	//exhaustruct:optional
	mu sync.Mutex
	//exhaustruct:optional
	removed []string
	//exhaustruct:optional
	left *workloads.FilesLeft // What the next deletions leave.
	//exhaustruct:optional
	fails error
}

func (d *deleting) Delete(_ context.Context, id string) (*workloads.FilesLeft, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.removed = append(d.removed, id)

	return d.left, d.fails
}

func (d *deleting) deletes() []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return slices.Clone(d.removed)
}

// dooming is a server that wants a workload deleted until the worker confirms it.
type dooming struct {
	*standInServer

	//exhaustruct:optional
	mu sync.Mutex
	//exhaustruct:optional
	out []workloads.Deletion
	//exhaustruct:optional
	confirmed []workloads.DeletionReport
}

func (s *dooming) Report(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	answer, err := s.standInServer.Report(ctx, report)

	s.mu.Lock()
	defer s.mu.Unlock()

	answer.Deletions = slices.Clone(s.out)

	return answer, err
}

func (s *dooming) ConfirmDeletion(_ context.Context, report workloads.DeletionReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.confirmed = append(s.confirmed, report)
	s.out = nil

	return nil
}

func (s *dooming) confirmations() []workloads.DeletionReport {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.confirmed)
}

func deletingWorker(
	t *testing.T, folders *deleting, server *dooming,
) (context.CancelFunc, <-chan struct{}) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	lines := new(strings.Builder)

	reporter := serving().reporter()
	reporter.Platform, reporter.Folders = onLinux, folders
	reporter.Hypervisor = hypervisorOf(onLinux)
	reporter.Sender, reporter.Ends, reporter.Deletions = server, server, server
	reporter.Open = func(context.Context) (*Identity, error) {
		return &Identity{
			ID: workerID, Run: 1, Renew: nil, Close: func() error { return nil },
		}, nil
	}

	go func() {
		defer close(done)

		reporter.Run(ctx, slog.New(slog.NewTextHandler(lines, nil)))
	}()

	return cancel, done
}

// Safety: a worker removes a workload's files only once its virtual machine is
// proven gone and the server has taken its end. Liveness: after that, it does,
// and says what's left.
func TestDeletionWaitsForTheEnd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		instance := running(0)
		instance.WorkloadID = doomedWorkload
		folders := &deleting{disks: disksOf(instance)}
		folders.left = &workloads.FilesLeft{Path: "/state/0", Reason: "locked"}

		server := &dooming{standInServer: newStandIn(instance)}
		server.out = []workloads.Deletion{{WorkloadID: doomedWorkload, Number: 4}}

		// The server answers, but takes no message about the instance yet.
		var takes atomic.Bool

		server.hold = func(context.Context, string) error {
			if takes.Load() {
				return nil
			}

			return errAway
		}

		cancel, done := deletingWorker(t, folders, server)
		defer func() { cancel(); <-done }()

		time.Sleep(time.Minute)

		if got := folders.deletes(); got != nil {
			t.Fatalf("deleted %v while the instance ran", got)
		}

		folders.change(0, exits(0))
		folders.change(0, ends)
		time.Sleep(time.Minute)

		if got := folders.deletes(); got != nil {
			t.Fatalf("deleted %v before the server took the end", got)
		}

		takes.Store(true)
		time.Sleep(time.Minute)
		checkConfirmed(t, folders, server)
	})
}

func checkConfirmed(t *testing.T, folders *deleting, server *dooming) {
	t.Helper()

	got := server.confirmations()
	if len(folders.deletes()) == 0 || len(got) != 1 || got[0].Number != 4 || got[0].Run != 1 ||
		got[0].WorkerID != workerID || got[0].Left == nil || got[0].Left.Path != "/state/0" {
		t.Fatalf("deleted %v, confirmed %+v", folders.deletes(), got)
	}
}

// Safety: while a deletion can't tell that the virtual machine is gone, the
// server gets no word about it, and the worker tries again.
func TestDeletionNotConfirmedWithoutProof(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := &deleting{disks: disksOf(), fails: errWorkerFixture}
		server := &dooming{standInServer: newStandIn()}
		server.out = []workloads.Deletion{{WorkloadID: doomedWorkload, Number: 1}}

		cancel, done := deletingWorker(t, folders, server)
		defer func() { cancel(); <-done }()

		time.Sleep(time.Minute)

		if len(folders.deletes()) < 2 || len(server.confirmations()) != 0 {
			t.Errorf("deleted %v, confirmed %+v", folders.deletes(), server.confirmations())
		}
	})
}

// ask has the next answers ask for this deletion.
func (s *dooming) ask(deletion workloads.Deletion) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.out = []workloads.Deletion{deletion}
}

// Safety: without a request to delete its workload, the worker keeps the files of
// one that failed to start, also once the server has taken its end. Liveness: with
// a request, they go.
func TestFailedStartKeepsFiles(t *testing.T) {
	t.Parallel()

	for name, reason := range map[string]string{
		"the boot failed":  workloads.BootFailedReason,
		"the image failed": workloads.ImageReason,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { keptUntilAsked(t, reason) })
		})
	}
}

func keptUntilAsked(t *testing.T, reason string) {
	t.Helper()

	instance := folder(0)
	instance.WorkloadID, instance.Gone = doomedWorkload, true
	instance.Cause = &workloads.Cause{Reason: reason, At: time.Unix(1, 0), Grace: 0}

	folders := &deleting{disks: disksOf(instance)}
	server := &dooming{standInServer: newStandIn(instance)}

	cancel, done := deletingWorker(t, folders, server)
	defer func() { cancel(); <-done }()

	time.Sleep(time.Minute)

	if answer := folders.look(0).Answer; answer != domain.EndedAnswer {
		t.Fatalf("the server hasn't taken the end: %q", answer)
	}

	if got := folders.deletes(); got != nil {
		t.Fatalf("deleted %v, and nobody asked", got)
	}

	server.ask(workloads.Deletion{WorkloadID: doomedWorkload, Number: 1})
	time.Sleep(time.Minute)

	if got := folders.deletes(); !slices.Equal(got, []string{doomedWorkload}) {
		t.Errorf("asked to delete, the worker deleted %v", got)
	}
}
