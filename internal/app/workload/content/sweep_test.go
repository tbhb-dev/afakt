// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package content_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errDown, errFull = errors.New("down"), errors.New("full")

// expiring is a database whose look for expired content fails as a test says.
type expiring struct {
	content.Records

	answers []error
	looks   int
}

func (r *expiring) ExpiredContent(context.Context, time.Time, time.Time, string) ([]string, error) {
	answer := r.answers[min(r.looks, len(r.answers)-1)]
	r.looks++

	return nil, answer
}

func (r *expiring) DeletingContent(context.Context, string) ([]workload.Content, error) {
	return nil, nil
}

func (r *expiring) DeploymentID(context.Context) (string, error) { return "deployment", nil }

// nothing is an object store without any message.
type nothing struct{ content.Objects }

func (nothing) WalkMetadata(context.Context, uint64, func([]content.Metadata)) error { return nil }

func (nothing) WalkChunks(context.Context, func([]content.Chunk)) error { return nil }

// A failed sweep gets logged once for each change, and the next one tries again
// after the interval.
func TestRunLogsEachChangeOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		records := &expiring{nil, []error{errDown, errDown, errFull, nil, nil, errDown}, 0}

		var logged strings.Builder

		service := content.New(records, "project", time.Now)
		service.Connect(nothing{nil})

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})

		go func() {
			defer close(done)

			service.Run(ctx, slog.New(slog.NewTextHandler(&logged, nil)), time.Minute)
		}()

		time.Sleep(5*time.Minute + time.Second)
		cancel()
		<-done

		if records.looks != 6 {
			t.Errorf("got %d sweeps, want 6", records.looks)
		}

		for message, want := range map[string]int{
			"error=down": 2, "error=full": 1, "cleaned up workload content again": 1,
		} {
			if got := strings.Count(logged.String(), message); got != want {
				t.Errorf("%q logged %d times, want %d:\n%s", message, got, want, logged.String())
			}
		}
	})
}
