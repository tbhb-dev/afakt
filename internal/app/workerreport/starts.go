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

// tidy does the work that the folders call for, from the first report on, until
// ctx ends.
func (r Reporter) tidy(ctx context.Context, log *slog.Logger, reported <-chan struct{}) {
	select {
	case <-reported:
	case <-ctx.Done():
		return
	}

	var work attempts
	defer work.wait()

	for ctx.Err() == nil {
		for _, start := range r.Folders.Scan(ctx).Starts {
			if start.Held || start.Gone {
				continue
			}

			work.start(ctx, start.Dir, func() error { return r.Folders.Clean(ctx, start) },
				func(err error) {
					log.WarnContext(ctx, "virtual machine not proven gone",
						"folder", start.Dir, "error", err)
				})
		}

		select {
		case <-ctx.Done():
		case <-time.After(glance):
		}
	}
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
