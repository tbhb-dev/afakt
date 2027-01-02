// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// The server stores what workloads write, and deletes what nothing
// refers to anymore. A write is confirmed only when its database row says so:
// first a row with the state writing, then the object, then available, and then
// the answer. The database settles every race between these steps and a sweep.

// releaseTime limits how long a failed write takes to mark its own record.
const releaseTime = 10 * time.Second

// ContentService stores content for one server.
type ContentService struct {
	records ContentRecords
	objects ContentStore
	project string
	now     func() time.Time
	log     *slog.Logger
	// writes and transfers have a slot for each input that's being stored or
	// sent, which holds its bytes in memory.
	writes, transfers chan struct{}
}

// NewContentService returns the service of a server's database, d.Store, and its
// object store, d.Content, with the clock that says how old things are.
func NewContentService(d Deps, project string, now func() time.Time) *ContentService {
	return &ContentService{
		records: d.Store, objects: d.Content, project: project,
		now:       now,
		log:       slog.New(slog.DiscardHandler),
		writes:    make(chan struct{}, domain.MaxInputWrites),
		transfers: make(chan struct{}, domain.MaxInputTransfers),
	}
}

// HoldContent keeps available content of the server's project from the sweep on
// behalf of owner, until owner releases it. It fails with
// [workloads.ErrContentNotAvailable] if the content isn't available anymore.
func (s *ContentService) HoldContent(ctx context.Context, contentID, owner string) error {
	return errors.Join(s.records.HoldContent(ctx, s.project, contentID, owner))
}

// ReleaseContent drops owner's hold on contentID. It does nothing if owner
// doesn't hold it.
func (s *ContentService) ReleaseContent(ctx context.Context, contentID, owner string) error {
	return errors.Join(s.records.ReleaseContent(ctx, s.project, contentID, owner))
}

// describe returns the record of data that's about to be written.
func (s *ContentService) describe(
	ctx context.Context, data []byte,
) (workloads.Content, error) {
	var content workloads.Content

	// The database's ID starts the name of each of its objects. It keeps the
	// objects of two databases apart that share a store.
	deployment, err := s.records.DeploymentID(ctx)
	if err != nil {
		return content, err
	}

	now := s.now()
	content.ID = typeid.New("workload_content", now, idbytes.New())
	content.ProjectID, content.ObjectName = s.project, deployment+"/"+content.ID
	content.Size, content.Digest = int64(len(data)), domain.Digest(data)
	content.CreatedAt, content.WriteUntil = now, now.Add(domain.ContentWriteTime)

	return content, nil
}

// write puts the object of a record that's writing.
func (s *ContentService) write(
	ctx context.Context, content workloads.Content, data []byte,
) (string, error) {
	ctx, cancel := context.WithDeadline(ctx, content.WriteUntil)
	defer cancel()

	nuid, err := s.objects.Put(ctx, content.ObjectName, data)
	if err != nil {
		return "", fmt.Errorf("write content: %w", err)
	}

	return nuid, nil
}

// release cleans up after a failed write, and returns why the write failed. A
// failed cleanup only reaches the log: the sweep deletes the record once its
// time to write is over.
func (s *ContentService) release(
	ctx context.Context,
	content workloads.Content,
	cause error,
) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTime)
	defer cancel()

	err := s.cleanUp(ctx, content)
	if err != nil {
		s.log.WarnContext(ctx, "couldn't discard the record of a failed write, and the sweep "+
			"deletes it later", "content", content.ID, "error", err)
	}

	return cause
}

// cleanUp marks the record of a failed write, so that it takes no room.
func (s *ContentService) cleanUp(ctx context.Context, content workloads.Content) error {
	return errors.Join(s.records.DiscardContent(ctx, content.ID, s.now()))
}
