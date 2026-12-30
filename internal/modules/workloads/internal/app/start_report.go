// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The starts that the worker has from the server come from the folders of their
// workloads, so that a worker that has started again still knows them.

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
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
	Scan(ctx context.Context) workloads.Folders
	// Clean deletes what the supervisor of a dead start has left. It can be slow.
	Clean(ctx context.Context, start workloads.Folder) error
	// Answered records the server's last word about a start, so that it lasts.
	Answered(ctx context.Context, start workloads.Folder, answer string) error
}

// entries returns the entries of a report, and whether they're all of them.
func entries(found workloads.Folders) ([]workloads.StartReport, bool) {
	list := []workloads.StartReport{}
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
