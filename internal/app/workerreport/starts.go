// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

// The starts that the worker has from the server come from the folders of their
// workloads, so that a worker that has started again still knows them.

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

const (
	// foldersUnread is why a worker isn't ready while its list of starts may lack one.
	foldersUnread = "WorkloadFoldersUnread"
	// maxEntries is the most starts that one report can have.
	maxEntries = 128

	// glance is the time between two looks at the folders for work to do.
	glance = time.Second
	// The pause after a failure doubles from the first one to the longest one.
	firstPause, longestPause = time.Second, time.Minute
)

// Folders has the records of the starts that the worker has from the server.
type Folders interface {
	// Scan looks at each folder. It's quick, and changes nothing.
	Scan(ctx context.Context) worker.Folders
	// Clean deletes what the supervisor of a dead start has left. It can be slow.
	Clean(ctx context.Context, start worker.Folder) error
	// Answered records the server's last word about a start, so that it lasts.
	Answered(ctx context.Context, start worker.Folder, answer string) error
	// Cause stores why the worker ends a start, so that it lasts. The first
	// reason stays.
	Cause(ctx context.Context, start worker.Folder, cause worker.Cause) error
	// Stop ends the virtual machine of a start with a stored reason. It can take
	// the whole grace period.
	Stop(ctx context.Context, start worker.Folder) error
	// Taking is what the worker does with a start before and at its boot.
	Taking
}

// Taking is how a reserved start gets from its preparation to its boot, in the
// folders of the starts.
type Taking interface {
	// Prepare gets the images of a start, without booting. progress hears a
	// number that only grows. A [worker.PreparationError] says why it can't.
	Prepare(ctx context.Context, needs worker.Preparation, progress func(int64)) error
	// Intend stores the intent to claim a start, so that it lasts.
	Intend(ctx context.Context, intent worker.Intent) error
	// Received stores the answer to the claim of a start, so that it lasts.
	Received(ctx context.Context, start worker.Folder, answer worker.ClaimAnswer) error
	// Boot boots a claimed start, if it's still due and both room and the other
	// starts leave it the room. It returns once the supervisor has taken over, and
	// a start never boots twice.
	Boot(ctx context.Context, start worker.Folder, room func(context.Context) bool) error
	// Input puts the whole input of a start into a private file of it.
	Input(ctx context.Context, start worker.Folder, data []byte) error
	// DropInput deletes that file.
	DropInput(ctx context.Context, start worker.Folder) error
}

// entries returns the entries of a report, and whether they're all of them.
func entries(found worker.Folders) ([]worker.StartReport, bool) {
	list := []worker.StartReport{}
	complete := len(found.Unread) == 0

	for _, start := range found.Starts {
		switch {
		case !start.Listed():
		case len(list) == maxEntries:
			complete = false
		default:
			list = append(list, start.Entry())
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
		log.WarnContext(ctx, "workload folders not read, so the list of starts isn't complete",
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

// wait returns once no work runs.
func (a *attempts) wait() { a.group.Wait() }

// marks is a set of folders that several goroutines use.
type marks struct {
	mu  sync.Mutex
	set map[string]bool
}

func (m *marks) add(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.set == nil {
		m.set = make(map[string]bool)
	}

	m.set[key] = true
}

func (m *marks) has(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.set[key]
}

// heed stores the stops of an answer, so that a worker that starts again still
// carries them out. Only after that may a report repeat the answer's number.
// A stop with another reservation than the folder's stops nothing. One for a
// start that the server doesn't know only forbids a boot that's still due.
func (r Reporter) heed(ctx context.Context, log *slog.Logger, stops []worker.Stop) error {
	if len(stops) == 0 {
		return nil
	}

	found := r.Folders.Scan(ctx)
	// A folder that's no evidence may be the one of a stop.
	failed := errors.Join(found.Unread...)

	for _, stop := range stops {
		r.taken.stop(worker.Offer{StartID: stop.StartID, Reservation: stop.Reservation})

		for _, start := range found.Starts {
			if start.StartID == stop.StartID {
				failed = errors.Join(failed, r.heedOne(ctx, log, start, stop))
			}
		}
	}

	return failed
}

// heedOne stores the reason of a stop that names the start of a folder.
func (r Reporter) heedOne(
	ctx context.Context, log *slog.Logger, start worker.Folder, stop worker.Stop,
) error {
	switch {
	case start.Answer != "" || start.Cause != nil:
	case stop.Unknown && !start.Waits(): // Nothing destroys what runs.
	case start.Reservation != stop.Reservation:
		log.WarnContext(ctx, "a stop names another reservation, so it stops nothing",
			"start", stop.StartID, "stop_reservation", stop.Reservation,
			"reservation", start.Reservation)
	default:
		return r.Folders.Cause(ctx, start, worker.Cause{
			Reason: worker.StoppedReason, At: time.Now(), Grace: stop.Grace,
		})
	}

	return nil
}

// limit stores that a start's deadline or time to live is over, from the times
// of its stored receipt, so that the next look stops it. A worker that was off
// meanwhile finds the same.
func (d *delivery) limit(ctx context.Context, start worker.Folder) {
	now := time.Now()

	reason := start.Overdue(now)
	if reason == "" {
		return
	}

	d.work.start(ctx, "limit "+start.Dir, func() error {
		return d.Folders.Cause(ctx, start, worker.Cause{
			Reason: reason, At: now, Grace: worker.DefaultTerminationGrace,
		})
	}, func(err error) {
		d.log.WarnContext(ctx, "the end of a start's time not recorded",
			"start", start.StartID, "error", err)
	})
}

// halt has the machine of a start with a stored reason stopped.
func (d *delivery) halt(ctx context.Context, start worker.Folder) {
	if start.Cause == nil || !start.Held || start.Answer != "" {
		return
	}

	d.work.start(ctx, "stop "+start.Dir,
		func() error { return d.Folders.Stop(ctx, start) },
		func(err error) {
			d.log.WarnContext(ctx, "virtual machine not stopped",
				"start", start.StartID, "error", err)
		})
}

// boot has a claimed start booted, once its input is there. It goes on beside
// everything else. The limits of the start end a download that never works.
// Without an accepted report of this run, nothing boots: an answer may have a
// stop that the worker doesn't know of.
func (d *delivery) boot(ctx context.Context, sender *worker.Claim, start worker.Folder) {
	due := start.Unbooted && start.Cause == nil && !start.Held && start.Answer == ""
	if !due || sender == nil || d.Room == nil {
		return
	}

	d.work.start(ctx, "boot "+start.Dir,
		func() error {
			ready, err := d.input(ctx, *sender, start)
			if err != nil || !ready {
				return err
			}

			return d.Folders.Boot(ctx, start, d.free)
		},
		func(err error) {
			d.log.WarnContext(ctx, "start not booted", "start", start.StartID, "error", err)
		})
}

// free says whether a start may boot now.
func (d *delivery) free(ctx context.Context) bool {
	return !d.taken.holds() && d.Room.Free(ctx)
}

// input gets the input of a start into its folder, and says whether it's there.
// A start whose input the server no longer has ends.
func (d *delivery) input(
	ctx context.Context, claim worker.Claim, start worker.Folder,
) (bool, error) {
	if start.HasInput {
		return true, nil
	}

	if d.Starts == nil {
		return false, nil
	}

	claim.StartID, claim.Reservation = start.StartID, start.Reservation

	data, err := d.Starts.Input(ctx, claim)
	if _, gone := errors.AsType[worker.RefusalError](err); gone {
		d.log.WarnContext(ctx, "the input of a start is gone, so it ends",
			"start", start.StartID, "error", err)

		return false, d.Folders.Cause(ctx, start, worker.Cause{
			Reason: worker.InputReason, At: time.Now(), Grace: worker.DefaultTerminationGrace,
		})
	}

	if err == nil {
		err = d.Folders.Input(ctx, start, data)
	}

	return err == nil, errors.Join(err)
}

// drop deletes the input of a start once its virtual machine is proven gone.
func (d *delivery) drop(ctx context.Context, start worker.Folder) {
	if !start.HasInput || !start.Gone || start.Waits() {
		return
	}

	d.work.start(ctx, "input "+start.Dir,
		func() error { return d.Folders.DropInput(ctx, start) },
		func(err error) {
			d.log.WarnContext(ctx, "input not deleted", "start", start.StartID, "error", err)
		})
}
