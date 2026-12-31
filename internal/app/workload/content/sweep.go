// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package content

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Start gives the service its object store and its log before the first request. A server
// that alone holds its database also sweeps the content from now on. The function
// that Start returns ends the sweeps and waits for the one that runs. The loss of
// the lock ends ctx, and so the sweeps too. A nil service stores nothing.
func (s *Service) Start(
	ctx context.Context, log *slog.Logger, objects Objects, sole bool,
) func() {
	if s == nil {
		return func() {}
	}

	s.Connect(objects)
	s.log = log

	if !sole {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		s.Run(ctx, log, workload.ContentSweepInterval)
	}()

	return func() { cancel(); <-done }
}

// Run sweeps the stored content at once and then after each interval, until ctx
// ends. One sweep follows another, so they never overlap. It logs a failure once
// for each change, and the next sweep tries again.
func (s *Service) Run(ctx context.Context, log *slog.Logger, interval time.Duration) {
	var failure string

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for ctx.Err() == nil {
		err := s.Sweep(ctx)

		switch {
		case ctx.Err() != nil:
			return
		case err != nil && err.Error() != failure:
			failure = err.Error()
			log.WarnContext(ctx, "couldn't clean up workload content, and tries again",
				"error", err)
		case err == nil && failure != "":
			failure = ""

			log.InfoContext(ctx, "cleaned up workload content again")
		}

		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// Sweep deletes content that was never completed in time, content that no row
// refers to and that became available at least [workload.UnreferencedContentAge]
// ago, and what no record knows in the object store. It first marks
// the record, then removes the object, and deletes the record last, so the next
// sweep goes on after a crash at any of these points.
//
// Content of a workload that exists stays, because the rows of its starts and
// parts refer to it.
func (s *Service) Sweep(ctx context.Context) error {
	return errors.Join(s.mark(ctx), s.remove(ctx), s.leftovers(ctx))
}

// failures keeps one error for each cause, with the first content that met it.
// Records come in the order of their IDs, so that the text of a sweep's error
// changes only when a cause does, and not as more content expires.
type failures struct {
	causes map[string]bool
	errs   []error
}

func (f *failures) add(what, name string, err error) {
	if err == nil || f.causes[err.Error()] {
		return
	}

	if f.causes == nil {
		f.causes = map[string]bool{}
	}

	f.causes[err.Error()] = true
	f.errs = append(f.errs, fmt.Errorf("%s %s: %w", what, name, err))
}

func (s *Service) mark(ctx context.Context) error {
	var (
		after  string
		failed failures
	)

	now := s.now()
	before := now.Add(-workload.UnreferencedContentAge)

	for {
		page, err := s.records.ExpiredContent(ctx, now, before, after)
		if err != nil || len(page) == 0 {
			return errors.Join(append(failed.errs, err)...)
		}

		for _, id := range page {
			failed.add("mark", id, s.records.MarkContent(ctx, id, now, before))
		}

		after = page[len(page)-1]
	}
}

func (s *Service) remove(ctx context.Context) error {
	var (
		after  string
		failed failures
	)

	for {
		page, err := s.records.DeletingContent(ctx, after)
		if err != nil || len(page) == 0 {
			return errors.Join(append(failed.errs, err)...)
		}

		for _, content := range page {
			err = s.objects.Remove(ctx, content.ObjectName, content.ObjectNUID)
			if err == nil {
				err = s.records.RemoveContent(ctx, content.ID)
			}

			failed.add("delete", content.ID, err)
		}

		after = page[len(page)-1].ID
	}
}
