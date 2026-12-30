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

func (r *expiring) DeploymentID(context.Context) (string, error) { return deployment, nil }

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

// Only a server that alone holds its database sweeps, and the sweeps end with the
// context of the lock.
func TestStartSweepsWithTheLock(t *testing.T) {
	t.Parallel()

	for _, sole := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			records := &expiring{nil, []error{nil}, 0}
			ctx, lose := context.WithCancel(t.Context())
			service := content.New(records, "project", time.Now)
			stop := service.Start(ctx, slog.New(slog.DiscardHandler), nothing{nil}, sole)

			time.Sleep(workload.ContentSweepInterval + time.Second)
			lose()
			synctest.Wait()

			atLoss := records.looks

			time.Sleep(2 * workload.ContentSweepInterval)
			stop()

			want := map[bool]int{false: 0, true: 2}[sole]
			if atLoss != want || records.looks != want {
				t.Errorf("sole %t: %d sweeps before the loss and %d after, want %d",
					sole, atLoss, records.looks-atLoss, want)
			}
		})
	}

	var none *content.Service

	none.Start(t.Context(), slog.Default(), nil, true)()
}

// stuck is a database with content to delete from a store that's down.
type stuck struct {
	content.Records

	rows []workload.Content
}

func (*stuck) DeploymentID(context.Context) (string, error) { return deployment, nil }

func (*stuck) ExpiredContent(context.Context, time.Time, time.Time, string) ([]string, error) {
	return nil, nil
}

func (s *stuck) DeletingContent(_ context.Context, after string) ([]workload.Content, error) {
	if after != "" {
		return nil, nil
	}

	return s.rows, nil
}

type down struct{ nothing }

func (down) Remove(context.Context, string, string) error { return errDown }

// A sweep's error says each cause once, so that more expired content doesn't
// make it another error.
func TestSweepSaysEachCauseOnce(t *testing.T) {
	t.Parallel()

	var first, second workload.Content

	first.ID, second.ID = "first", "second"
	records := &stuck{nil, []workload.Content{first}}
	service := content.New(records, "project", time.Now)
	service.Connect(down{nothing{nil}})

	one := service.Sweep(t.Context())

	records.rows = append(records.rows, second)
	two := service.Sweep(t.Context())

	if !errors.Is(one, errDown) || two == nil || one.Error() != two.Error() ||
		!strings.Contains(one.Error(), "delete first") {
		t.Errorf("got %v, then %v", one, two)
	}
}
