// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// swept counts the looks of the sweeps at the database.
type swept struct {
	content.Records

	looks atomic.Int32
}

func (s *swept) ExpiredContent(context.Context, time.Time, time.Time, string) ([]string, error) {
	s.looks.Add(1)

	return nil, nil
}

func (s *swept) DeletingContent(context.Context, string) ([]workload.Content, error) {
	return nil, nil
}

func (s *swept) DeploymentID(context.Context) (string, error) { return "deployment", nil }

// nothing is an object store without any message.
type nothing struct{ content.Objects }

func (nothing) WalkMetadata(context.Context, uint64, func([]content.Metadata)) error { return nil }

func (nothing) WalkChunks(context.Context, func([]content.Chunk)) error { return nil }

// Only a server that alone holds its database sweeps, and the sweeps end with the
// context of the lock.
func TestContentSweepsNeedTheLock(t *testing.T) {
	t.Parallel()

	for _, sole := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			records := new(swept)
			ctx, lose := context.WithCancel(t.Context())
			contents := content.New(records, "project", time.Now)
			stop := startContent(ctx, slog.New(slog.DiscardHandler), contents, nothing{nil}, sole)

			time.Sleep(workload.ContentSweepInterval + time.Second)
			lose()
			synctest.Wait()

			atLoss := records.looks.Load()

			time.Sleep(2 * workload.ContentSweepInterval)
			stop()

			want := map[bool]int32{false: 0, true: 2}[sole]
			if atLoss != want || records.looks.Load() != want {
				t.Errorf("sole %t: %d sweeps before the loss and %d after, want %d",
					sole, atLoss, records.looks.Load()-atLoss, want)
			}
		})
	}

	startContent(t.Context(), slog.Default(), nil, nil, true)()
}
