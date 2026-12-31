// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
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

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errUnreadable = errors.New("folder /state/managed/1: permission denied")

// noFolders is a worker without an instance from the server.
type noFolders struct{ Taking }

func (noFolders) Scan(context.Context) workloads.Folders {
	var none workloads.Folders

	return none
}

func (noFolders) Clean(context.Context, workloads.Folder) error { return nil }

func (noFolders) Answered(context.Context, workloads.Folder, string) error { return nil }

func (noFolders) Cause(context.Context, workloads.Folder, workloads.Cause) error { return nil }

func (noFolders) Stop(context.Context, workloads.Folder) error { return nil }

func (noFolders) Delete(context.Context, string) (*workloads.FilesLeft, error) {
	var none *workloads.FilesLeft

	return none, nil
}

func (noFolders) Input(context.Context, workloads.Folder, []byte) error { return nil }

func (noFolders) DropInput(context.Context, workloads.Folder) error { return nil }

func (noFolders) OpenOutput(
	context.Context,
	workloads.Folder,
	workloads.Stream,
) (io.ReadSeekCloser, error) {
	return nil, fs.ErrNotExist
}

func (noFolders) Parts(context.Context, workloads.Folder, workloads.Stream) ([]int64, error) {
	return nil, nil
}

func (noFolders) KeepParts(context.Context, workloads.Folder, workloads.Stream, []int64) error {
	return nil
}

// disks stands in for the folders of the workloads from the server.
type disks struct {
	noFolders

	mu        sync.Mutex
	instances []workloads.Folder
	unread    []error
	clean     func(ctx context.Context, instance workloads.Folder) error
	cleaned   []string
	scanned   func()
	answer    func(instance workloads.Folder, answer string) error
}

func (d *disks) Scan(context.Context) workloads.Folders {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.scanned != nil {
		d.scanned()
	}

	return workloads.Folders{Instances: slices.Clone(d.instances), Unread: slices.Clone(d.unread)}
}

func (d *disks) Clean(ctx context.Context, instance workloads.Folder) error {
	d.mu.Lock()
	clean := d.clean
	d.cleaned = append(d.cleaned, instance.InstanceID)
	d.mu.Unlock()

	if clean == nil {
		return nil
	}

	return clean(ctx, instance)
}

// Answered writes the server's last word into the folder, if answer allows it.
func (d *disks) Answered(_ context.Context, instance workloads.Folder, answer string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.answer != nil {
		err := d.answer(instance, answer)
		if err != nil {
			return err
		}
	}

	for index := range d.instances {
		if d.instances[index].Dir == instance.Dir {
			d.instances[index].Answer = answer
		}
	}

	return nil
}

func (d *disks) set(change func()) {
	d.mu.Lock()
	defer d.mu.Unlock()

	change()
}

func folder(number int) workloads.Folder {
	var instance workloads.Folder

	instance.Dir, instance.InstanceID = fmt.Sprintf(
		"/state/%d",
		number,
	), fmt.Sprintf(
		"instance-%d",
		number,
	)
	instance.Reservation = 1

	return instance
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
	reporter.Hypervisor = hypervisorOf(platform)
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

// Safety: a report names each instance that's still on the worker, and leaves out
// one only once the server has had its last word and the machine is gone. More
// than a report can have never count as all of them.
func TestEntries(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var found workloads.Folders

		count := rapid.SampledFrom([]int{0, 1, 5, maxEntries, maxEntries + 3}).Draw(run, "count")
		listed := 0

		for number := range count {
			instance := folder(number)

			if number < 5 {
				instance.Gone = rapid.Bool().Draw(run, "gone")
				instance.Answer = rapid.SampledFrom([]string{"", domain.EndedAnswer}).
					Draw(run, "answer")
			}

			if !instance.Gone || instance.Answer == "" {
				listed++
			}

			found.Instances = append(found.Instances, instance)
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
		folders.instances = []workloads.Folder{folder(1)}
		stand := serving(answer{0, nil}, answer{0, nil}, answer{0, nil})

		var (
			sent      counted
			cleanedAt []int // The reports sent by each cleanup.
		)

		sent.server = stand
		folders.clean = func(ctx context.Context, _ workloads.Folder) error {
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

func (c *counted) Report(ctx context.Context, report workloads.Report) (workloads.Answer, error) {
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
		folders.instances = []workloads.Folder{folder(1), held}

		start := time.Now()

		var tries []time.Duration

		folders.clean = func(context.Context, workloads.Folder) error {
			tries = append(tries, time.Since(start))
			if len(tries) < 9 {
				return errUnreadable
			}

			folders.set(func() { folders.instances[0].Gone = true })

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

		if !slices.Equal(pauses, want) || slices.Contains(folders.cleaned, held.InstanceID) {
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

		var report workloads.Report

		reporter := serving().reporter()
		reporter.Folders, reporter.Sender = folders, sender

		for _, wantErr := range []error{nil, errReportReplaced, nil, nil} {
			_, err := reporter.attempt(t.Context(), slog.New(slog.DiscardHandler), &report)
			if !errors.Is(err, wantErr) {
				t.Fatalf("report: %v, want %v", err, wantErr)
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

func (n *numbered) Report(_ context.Context, report workloads.Report) (workloads.Answer, error) {
	control := "none"
	if report.Control != nil {
		control = strconv.FormatInt(*report.Control, 10)
	}

	n.events = append(n.events, "report "+control)

	var got workloads.Answer

	if len(n.numbers) > 0 {
		got.Control, n.numbers = n.numbers[0], n.numbers[1:]
		got.Replaced = got.Control == 0
	}

	return got, nil
}
