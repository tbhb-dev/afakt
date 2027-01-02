// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The instances that the worker has from the server come from the folders of their
// workloads, so that a worker that has started again still knows them.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

const (
	// foldersUnread is why a worker isn't ready while its list of instances may lack one.
	foldersUnread = "WorkloadFoldersUnread"
	// maxEntries is the most instances that one report can have.
	maxEntries = 128

	// glance is the time between two looks at the folders for work to do.
	glance = time.Second
	// The pause after a failure doubles from the first one to the longest one.
	firstPause, longestPause = time.Second, time.Minute
)

// Folders has the records of the instances that the worker has from the server.
type Folders interface {
	// Scan looks at each folder. A claim intent or receipt whose write is not
	// known to be durable is no evidence. Scan is quick and changes nothing.
	Scan(ctx context.Context) workloads.Folders
	// Clean deletes what the supervisor of a dead instance has left, and releases the
	// room of its disk. It succeeds only once its virtual machine is proven gone, and
	// it can be slow.
	Clean(ctx context.Context, instance workloads.Folder) error
	// Answered records the server's last word about an instance, so that it lasts.
	Answered(ctx context.Context, instance workloads.Folder, answer string) error
	// Cause saves the first reason to end an instance.
	Cause(ctx context.Context, instance workloads.Folder, cause workloads.Cause) error
	// Adopt has the instance's supervisor listen to the worker with this run, which
	// refuses every lower run from then on. It fails without a supervisor that listens.
	Adopt(ctx context.Context, instance workloads.Folder, run int64) error
	// Stop ends a supervisor with the grace of the instance's cause, in the name of
	// the worker with this run. A cause that is a limit leaves the patch its time.
	Stop(ctx context.Context, instance workloads.Folder, run int64) error
	// OpenOutput opens the retained bytes of a stream. They only grow while the
	// instance's supervisor runs.
	OpenOutput(
		ctx context.Context,
		instance workloads.Folder,
		stream workloads.Stream,
	) (io.ReadSeekCloser, error)
	// Patch returns what the supervisor has left of the patch of an instance whose
	// virtual machine is gone.
	Patch(ctx context.Context, instance workloads.Folder) (workloads.KeptPatch, error)
	PartRecords
	Taking
}

// PartRecords has the sizes of the parts of each stream that the worker sends.
type PartRecords interface {
	// Parts returns the sizes, in order, of the parts of a stream that the worker
	// has set out to send.
	Parts(ctx context.Context, instance workloads.Folder, stream workloads.Stream) ([]int64, error)
	// KeepParts stores those sizes so that they last. A part goes only after that,
	// because the server takes it again only with the same bytes.
	KeepParts(
		ctx context.Context,
		instance workloads.Folder,
		stream workloads.Stream,
		sizes []int64,
	) error
}

// Taking prepares an instance and boots it from its durable claim receipt.
type Taking interface {
	// Prepare gets the images of an instance, and takes the private image from image.
	Prepare(
		ctx context.Context, needs workloads.Preparation, image workloads.InstanceImage,
		progress func(int64),
	) error
	IntentRecorder
	// Received durably stores the answer, including the receipt's deadline,
	// command, and LLM profile. An ended or stopped answer forbids a boot.
	Received(ctx context.Context, instance workloads.Folder, answer workloads.ClaimAnswer) error
	// Input durably puts the whole input of a claimed instance into its folder,
	// where only the worker's account can read it.
	Input(ctx context.Context, instance workloads.Folder, data []byte) error
	// DropInput deletes the input of an instance whose virtual machine is gone.
	DropInput(ctx context.Context, instance workloads.Folder) error
	// Boot checks room and rechecks the folder under its lock. It only boots
	// from a stored receipt and records the boot attempt before launching.
	// The supervisor outlives ctx and this program. run is the current one of the
	// worker's program, which the boot names to the server. reissue gets what the
	// supervisor needs for the workload API, right before it starts.
	Boot(
		ctx context.Context, instance workloads.Folder, run int64, room func(context.Context) bool,
		reissue func(context.Context) (handover.Access, error),
	) error
}

// FolderSlot accounts for the instances a worker holds on disk.
type FolderSlot struct{ Folders Folders }

// Held checks the folders for instances that occupy the slot.
func (s FolderSlot) Held(ctx context.Context) (workloads.Locks, error) {
	found := s.Folders.Scan(ctx)

	var locks workloads.Locks

	for _, instance := range found.Instances {
		if instance.TakesRoom() {
			locks.Held = append(locks.Held, instance.WorkloadID)
		}
	}

	locks.Unread = errors.Join(found.Unread...)

	return locks, nil
}

// entries returns the entries of a report, and whether they're all of them.
func entries(found workloads.Folders) ([]workloads.InstanceReport, bool) {
	list := []workloads.InstanceReport{}
	complete := len(found.Unread) == 0

	for _, instance := range found.Instances {
		switch {
		case !instance.Listed():
		case len(list) == maxEntries:
			complete = false
		default:
			list = append(list, instance.Entry())
		}
	}

	return list, complete
}

// sayUnread logs the folders that are no evidence, when they change.
func sayUnread(ctx context.Context, log *slog.Logger, said *string, unread []error) {
	now := ""

	err := errors.Join(unread...)
	if err != nil {
		now = err.Error()
	}

	switch now {
	case *said:
	case "":
		log.InfoContext(ctx, "every workload folder is read")
	default:
		log.WarnContext(ctx, "workload folders not read, so the list of instances isn't complete",
			"error", now)
	}

	*said = now
}

// attempts runs work by key, one at a time for each key and each beside the
// others, with a growing pause after a failure.
type attempts struct {
	mu      sync.Mutex
	group   sync.WaitGroup
	entries map[string]attempt
}

type attempt struct {
	running bool
	pause   time.Duration
	next    time.Time
}

// start runs run, unless it runs for key already or a pause goes on. failed hears
// an error of run.
func (a *attempts) start(ctx context.Context, key string, run func() error, failed func(error)) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.entries == nil {
		a.entries = make(map[string]attempt)
	}

	last := a.entries[key]
	if last.running || time.Now().Before(last.next) || ctx.Err() != nil {
		return
	}

	last.running = true
	a.entries[key] = last

	a.group.Go(func() {
		err := run()
		if err != nil && ctx.Err() == nil {
			failed(err)
		}

		a.mu.Lock()
		defer a.mu.Unlock()

		if err == nil {
			delete(a.entries, key)

			return
		}

		pause := min(max(last.pause+last.pause, firstPause), longestPause)
		a.entries[key] = attempt{running: false, pause: pause, next: time.Now().Add(pause)}
	})
}

// running says whether work has started for a key and has yet to return.
func (a *attempts) running(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.entries[key].running
}

// wait returns once no work runs.
func (a *attempts) wait() { a.group.Wait() }

// marks is a set of folders that several goroutines use.
type marks struct {
	mu  sync.Mutex
	set map[string]bool
}

// add puts key in the set, and says whether it wasn't there yet.
func (m *marks) add(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.set == nil {
		m.set = make(map[string]bool)
	}

	added := !m.set[key]
	m.set[key] = true

	return added
}

func (m *marks) has(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.set[key]
}
