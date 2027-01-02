// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// deployment is the ID of the database in these tests.
const deployment = "deployment"

// stored is a memory with the records of content too. It doesn't roll those back.
type stored struct {
	*memory

	content   map[string]workloads.Content
	available map[string]bool
	discarded map[string]bool
	parts     []workloads.StoredPart
	usage     domain.OutputUsage
}

func newStored() *stored {
	store := &stored{
		memory: oneInstance(), content: map[string]workloads.Content{},
		available: map[string]bool{}, discarded: map[string]bool{}, parts: nil,
		usage: domain.OutputUsage{Parts: 0, Stored: 0, Writing: 0},
	}

	return store
}

func (s *stored) DeploymentID(ctx context.Context) (string, error) {
	return deployment, s.call(ctx, "DeploymentID", 0)
}

func (s *stored) BeginContent(ctx context.Context, content workloads.Content) error {
	err := s.call(ctx, "BeginContent", 0)
	if err == nil {
		s.content[content.ID] = content
	}

	return err
}

func (s *stored) CompleteContent(ctx context.Context, id, _ string, _ time.Time) error {
	err := s.call(ctx, "CompleteContent", 0)
	if err == nil {
		s.available[id] = true
	}

	return err
}

func (s *stored) DiscardContent(ctx context.Context, id string, _ time.Time) error {
	s.discarded[id] = true

	return s.call(ctx, "DiscardContent", 0)
}

func (s *stored) ReadWorkerRow(ctx context.Context, id string) (domain.WorkerRow, error) {
	return s.worker(id), s.call(ctx, "ReadWorkerRow", 0)
}

func (s *stored) OutputPart(
	ctx context.Context, part workloads.OutputPart,
) (*workloads.StoredPart, error) {
	err := s.call(ctx, "OutputPart", 0)

	for _, found := range s.parts {
		if found.Offset == part.Offset {
			return &found, err
		}
	}

	return nil, err
}

func (s *stored) OutputUsage(
	ctx context.Context, _ workloads.OutputPart, _ time.Time,
) (domain.OutputUsage, error) {
	return s.usage, s.call(ctx, "OutputUsage", 0)
}

func (s *stored) MarkOutputMissing(ctx context.Context, id string, _ workloads.Stream) error {
	instance := s.instances[id]
	instance.Stdout.Missing, instance.OutputMissing = true, true
	s.instances[id] = instance

	return s.call(ctx, "MarkOutputMissing", 0)
}

func (s *stored) AppendPart(
	ctx context.Context, part workloads.OutputPart, contentID string,
) error {
	err := s.call(ctx, "AppendPart", 0)
	if err != nil {
		return err
	}

	s.parts = append(s.parts, workloads.StoredPart{
		Offset: part.Offset, Size: part.Size, Digest: part.Digest,
		ObjectName: s.content[contentID].ObjectName, ObjectNUID: fakeNUID,
	})
	instance := s.instances[part.InstanceID]
	instance.Stdout.Size = part.Offset + part.Size
	s.instances[part.InstanceID] = instance

	return nil
}

func (s *stored) DiscardStreamContent(
	ctx context.Context, _ string, _ workloads.Stream, _ time.Time,
) error {
	return s.call(ctx, "DiscardStreamContent", 0)
}

func (s *stored) OutputParts(
	ctx context.Context, query workloads.OutputQuery,
) (workloads.Output, []workloads.StoredPart, error) {
	return s.instances[query.InstanceID].Stdout, slices.Clone(
			s.parts,
		), s.call(
			ctx,
			"OutputParts",
			0,
		)
}

// shelf is an object store in memory.
type shelf struct {
	app.ContentStore

	objects map[string][]byte
	fails   error
	during  func() // Somebody else, while the bytes are written.
}

func (s *shelf) Put(_ context.Context, name string, data []byte) (string, error) {
	if s.during != nil {
		s.during()
	}

	s.objects[name] = slices.Clone(data)

	return fakeNUID, s.fails
}

func (s *shelf) Get(_ context.Context, name, _ string, _ int64) ([]byte, error) {
	data, found := s.objects[name]
	if !found {
		return nil, workloads.ErrContentDamaged
	}

	return data, s.fails
}

func contentService(store *stored, objects *shelf) *app.ContentService {
	return app.NewContentService(app.Deps{Store: store, Content: objects}, projectID, time.Now)
}

func newShelf() *shelf { return &shelf{nil, map[string][]byte{}, nil, nil} }
