// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

var errUnreadable = errors.New("folder /state/managed/1: permission denied")

// noFolders is a worker without a start from the server.
type noFolders struct{}

func (noFolders) Scan(context.Context) worker.Folders {
	var none worker.Folders

	return none
}

func (noFolders) Clean(context.Context, worker.Folder) error { return nil }

func (noFolders) Answered(context.Context, worker.Folder, string) error { return nil }

func (noFolders) Cause(context.Context, worker.Folder, worker.Cause) error { return nil }

func (noFolders) Stop(context.Context, worker.Folder) error { return nil }

func (noFolders) Prepare(context.Context, worker.Preparation, func(int64)) error { return nil }

func (noFolders) Intend(context.Context, worker.Intent) error { return nil }

func (noFolders) Received(context.Context, worker.Folder, worker.ClaimAnswer) error { return nil }

func (noFolders) Boot(context.Context, worker.Folder, func(context.Context) bool) error {
	return nil
}

func (noFolders) Input(context.Context, worker.Folder, []byte) error { return nil }

func (noFolders) DropInput(context.Context, worker.Folder) error { return nil }

// disks stands in for the folders of the workloads from the server.
type disks struct {
	noFolders

	mu      sync.Mutex
	starts  []worker.Folder
	unread  []error
	clean   func(ctx context.Context, start worker.Folder) error
	cleaned []string
	scanned func()
	answer  func(start worker.Folder, answer string) error

	caused  func() error // Fails a write of a reason to end.
	stop    func(ctx context.Context, start worker.Folder) error
	stopped []string
}

// Cause keeps the first reason, as the folder's record does.
func (d *disks) Cause(_ context.Context, start worker.Folder, cause worker.Cause) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.caused != nil {
		err := d.caused()
		if err != nil {
			return err
		}
	}

	for index := range d.starts {
		if d.starts[index].Dir == start.Dir && d.starts[index].Cause == nil {
			d.starts[index].Cause = &cause
		}
	}

	return nil
}

func (d *disks) Stop(ctx context.Context, start worker.Folder) error {
	d.mu.Lock()
	stop := d.stop
	d.stopped = append(d.stopped, start.StartID)
	d.mu.Unlock()

	if stop != nil {
		return stop(ctx, start)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	for index := range d.starts {
		if d.starts[index].Dir == start.Dir {
			d.starts[index].Held, d.starts[index].Gone = false, true
		}
	}

	return nil
}

func (d *disks) Scan(context.Context) worker.Folders {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.scanned != nil {
		d.scanned()
	}

	return worker.Folders{Starts: slices.Clone(d.starts), Unread: slices.Clone(d.unread)}
}

func (d *disks) Clean(ctx context.Context, start worker.Folder) error {
	d.mu.Lock()
	clean := d.clean
	d.cleaned = append(d.cleaned, start.StartID)
	d.mu.Unlock()

	if clean == nil {
		return nil
	}

	return clean(ctx, start)
}

// Answered writes the server's last word into the folder, if answer allows it.
func (d *disks) Answered(_ context.Context, start worker.Folder, answer string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.answer != nil {
		err := d.answer(start, answer)
		if err != nil {
			return err
		}
	}

	for index := range d.starts {
		if d.starts[index].Dir == start.Dir {
			d.starts[index].Answer = answer
		}
	}

	return nil
}

func (d *disks) set(change func()) {
	d.mu.Lock()
	defer d.mu.Unlock()

	change()
}

func folder(number int) worker.Folder {
	var start worker.Folder

	start.Dir, start.StartID = fmt.Sprintf("/state/%d", number), fmt.Sprintf("start-%d", number)
	start.Reservation = 1

	return start
}

// runFor runs a reporter of stand with these folders for length.
func runFor(
	t *testing.T,
	stand *server,
	folders Folders,
	platform string,
	length time.Duration,
) string {
	t.Helper()

	var lines strings.Builder

	ctx, cancel := context.WithTimeout(t.Context(), length)
	defer cancel()

	reporter := stand.reporter()
	reporter.Folders, reporter.Platform, stand.start = folders, platform, time.Now()
	reporter.Run(ctx, slog.New(slog.NewTextHandler(&lines, nil)))

	return lines.String()
}

// Safety: a list with a folder that nobody could read never counts as complete,
// and the worker isn't ready while it lasts. It looks again by itself.
func TestUnreadFolders(t *testing.T) {
	t.Parallel()

	for _, platform := range []string{onMac, onLinux} {
		synctest.Test(t, func(t *testing.T) {
			folders := new(disks)
			folders.unread = []error{errUnreadable}

			stand := serving(answer{0, nil}, answer{0, nil}, answer{0, nil})

			time.AfterFunc(15*time.Second, func() { folders.set(func() { folders.unread = nil }) })

			log := runFor(t, stand, folders, platform, 25*time.Second)

			healed := map[string]string{onMac: "", onLinux: takesNoLaunches}[platform]
			for index, want := range []string{foldersUnread, foldersUnread, healed} {
				report := stand.reports[index]
				if report.NotReadyReason != want || report.Complete != (index == 2) {
					t.Errorf("%s: report %d: %q, complete %t", platform, index,
						report.NotReadyReason, report.Complete)
				}
			}

			if strings.Count(log, errUnreadable.Error()) != 1 ||
				strings.Count(log, "every workload folder is read") != 1 {
				t.Errorf("%s: %s", platform, log)
			}
		})
	}
}

// Safety: a report names each start that's still on the worker, and leaves out
// one only once the server has had its last word and the machine is gone. More
// than a report can have never count as all of them.
func TestEntries(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var found worker.Folders

		count := rapid.SampledFrom([]int{0, 1, 5, maxEntries, maxEntries + 3}).Draw(run, "count")
		listed := 0

		for number := range count {
			start := folder(number)

			if number < 5 {
				start.Gone = rapid.Bool().Draw(run, "gone")
				start.Answer = rapid.SampledFrom([]string{"", worker.EndedAnswer}).
					Draw(run, "answer")
			}

			if !start.Gone || start.Answer == "" {
				listed++
			}

			found.Starts = append(found.Starts, start)
		}

		list, complete := entries(found)
		if len(list) != min(listed, maxEntries) || complete != (listed <= maxEntries) {
			run.Fatalf("%d of %d listed, complete %t", len(list), listed, complete)
		}
	})
}

// Liveness: the first report leaves before a slow cleanup is through, and the
// reports go on meanwhile.
func TestSlowCleanup(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := new(disks)
		folders.starts = []worker.Folder{folder(1)}
		stand := serving(answer{0, nil}, answer{0, nil}, answer{0, nil})

		var (
			sent      counted
			cleanedAt []int // The reports sent by each cleanup.
		)

		sent.server = stand
		folders.clean = func(ctx context.Context, _ worker.Folder) error {
			cleanedAt = append(cleanedAt, int(sent.reports.Load()))

			<-ctx.Done()

			return context.Cause(ctx)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
		defer cancel()

		reporter := stand.reporter()
		reporter.Folders, reporter.Sender, stand.start = folders, &sent, time.Now()
		reporter.Run(ctx, slog.New(slog.DiscardHandler))

		// One cleanup at a time for a folder, after the first report.
		if len(stand.reports) != 3 || !slices.Equal(cleanedAt, []int{1}) {
			t.Errorf("%d reports, cleanups after %v", len(stand.reports), cleanedAt)
		}
	})
}

// counted counts the reports, also for another goroutine.
type counted struct {
	server  *server
	reports atomic.Int32
}

func (c *counted) Report(ctx context.Context, report worker.Report) (worker.Answer, error) {
	c.reports.Add(1)

	return c.server.Report(ctx, report)
}

// A cleanup that fails comes again after a pause that grows up to a minute, and
// stops once the machine is proven gone.
func TestCleanupAgain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := new(disks)
		held := folder(2)
		held.Held = true
		folders.starts = []worker.Folder{folder(1), held}

		start := time.Now()

		var tries []time.Duration

		folders.clean = func(context.Context, worker.Folder) error {
			tries = append(tries, time.Since(start))
			if len(tries) < 9 {
				return errUnreadable
			}

			folders.set(func() { folders.starts[0].Gone = true })

			return nil
		}

		runFor(t, serving(answer{0, nil}), folders, onMac, 10*time.Minute)

		var pauses []time.Duration
		for index := 1; index < len(tries); index++ {
			pauses = append(pauses, tries[index]-tries[index-1])
		}

		want := []time.Duration{
			time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second,
			32 * time.Second, time.Minute, time.Minute,
		}

		if !slices.Equal(pauses, want) || slices.Contains(folders.cleaned, held.StartID) {
			t.Errorf("pauses %v, cleaned %v", pauses, folders.cleaned)
		}
	})
}

// Safety: each report has the control number of the last answer that had one,
// and the folders are read after it was stored.
func TestControlBeforeFolders(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := new(disks)
		sender := &numbered{numbers: []int64{4, 0, 7}, sent: nil, events: nil}
		folders.scanned = func() { sender.events = append(sender.events, looked) }

		var report worker.Report

		reporter := serving().reporter()
		reporter.Folders, reporter.Sender = folders, sender

		for range 4 {
			_, err := reporter.attempt(t.Context(), slog.New(slog.DiscardHandler), &report)
			if err != nil {
				t.Fatal(err)
			}
		}

		want := []string{
			looked, "report none", looked, "report 4", looked, "report 4", looked, "report 7",
		}
		if !slices.Equal(sender.events, want) {
			t.Errorf("got %v", sender.events)
		}
	})
}

const looked = "scan"

// numbered answers each report with the next control number.
type numbered struct {
	numbers, sent []int64
	events        []string
}

func (n *numbered) Report(_ context.Context, report worker.Report) (worker.Answer, error) {
	control := "none"
	if report.Control != nil {
		control = strconv.FormatInt(*report.Control, 10)
	}

	n.events = append(n.events, "report "+control)

	var got worker.Answer

	if len(n.numbers) > 0 {
		got.Control, n.numbers = n.numbers[0], n.numbers[1:]
	}

	return got, nil
}
