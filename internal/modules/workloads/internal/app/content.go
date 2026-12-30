// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package content stores what workloads read and write, and deletes what nothing
// refers to anymore. A write is confirmed only when its database row says so:
// first a row with the state writing, then the object, then its check, then
// available, and then the answer. The database settles every race between these
// steps and a sweep. The package belongs to the server.
package content

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// releaseTime limits how long a failed write takes to mark its own record.
const releaseTime = 10 * time.Second

// Records is the database's side of stored content.
type Records interface {
	SweptRecords
	OutputRecords

	// DeploymentID tells the database from every other one.
	DeploymentID(ctx context.Context) (string, error)
	// ClaimedInput returns where the input of a claimed start is.
	ClaimedInput(ctx context.Context, request workload.InputRequest) (workload.StoredPart, error)
	BeginContent(ctx context.Context, content workload.Content) error
	CompleteContent(ctx context.Context, id, nuid string, now time.Time) error
	DiscardContent(ctx context.Context, id string, now time.Time) error
}

// SweptRecords is what a sweep asks of the database.
type SweptRecords interface {
	ExpiredContent(ctx context.Context, now, unreferencedBefore time.Time,
		after string) ([]string, error)
	MarkContent(ctx context.Context, id string, now, unreferencedBefore time.Time) error
	DeletingContent(ctx context.Context, after string) ([]workload.Content, error)
	RemoveContent(ctx context.Context, id string) error
	// HasContent says whether a record names this object, by its name or its NUID.
	HasContent(ctx context.Context, objectName, nuid string) (bool, error)
}

// OutputRecords places the parts of output streams.
type OutputRecords interface {
	// AdmitOutput checks a part and records its content as writing, or returns
	// true with the answer to a part that needs no write.
	AdmitOutput(ctx context.Context, part workload.OutputPart, content workload.Content) (
		workload.OutputAnswer, bool, error)
	// CommitOutput appends a written part and makes its content available.
	CommitOutput(ctx context.Context, part workload.OutputPart, contentID, nuid string,
		now time.Time) (workload.OutputAnswer, error)
	// OutputParts returns a stream with the parts that have bytes of the range.
	OutputParts(ctx context.Context, query workload.OutputQuery) (
		workload.Output, []workload.StoredPart, error)
}

// Objects is the object store that holds the bytes.
type Objects interface {
	Messages

	// Put stores data as a new object, and returns the store's ID of its bytes.
	Put(ctx context.Context, name string, data []byte) (nuid string, err error)
	// Get returns the bytes of the object with this name and ID, at most limit
	// and one more. An object that's gone gives [workload.ErrContentDamaged].
	Get(ctx context.Context, name, nuid string, limit int64) ([]byte, error)
	// Remove removes the object's bytes and its metadata, and nothing else. It
	// succeeds if there's nothing to remove. An empty nuid means that the record
	// never learned it.
	Remove(ctx context.Context, name, nuid string) error
}

// Service stores content for one server.
type Service struct {
	records Records
	objects Objects
	project string
	now     func() time.Time
	writes  chan struct{}
	log     *slog.Logger
}

// New returns the service of a server's database, with the clock that says how
// old things are. The service needs [Service.Connect] before it can store
// anything.
func New(records Records, project string, now func() time.Time) *Service {
	return &Service{
		records: records, objects: nil, project: project,
		now: now, writes: make(chan struct{}, workload.MaxInputWrites),
		log: slog.New(slog.DiscardHandler),
	}
}

// Connect gives the service its object store. It comes before the first request.
func (s *Service) Connect(objects Objects) { s.objects = objects }

// describe returns the record of data that's about to be written.
func (s *Service) describe(
	ctx context.Context, kind workload.ContentKind, data []byte,
) (workload.Content, error) {
	var content workload.Content

	// The database's ID starts the name of each of its objects. It keeps the
	// objects of two databases apart that share a store.
	deployment, err := s.records.DeploymentID(ctx)
	if err != nil {
		return content, err
	}

	now := s.now()
	content.ID = typeid.New("workload_content", now, idbytes.New())
	content.ProjectID, content.ObjectName = s.project, deployment+"/"+content.ID
	content.Kind, content.Size, content.Digest = kind, int64(len(data)), workload.Digest(data)
	content.CreatedAt, content.WriteUntil = now, now.Add(workload.ContentWriteTime)

	return content, nil
}

// write puts the object of a record that's writing, and checks what the store has.
func (s *Service) write(
	ctx context.Context, content workload.Content, data []byte,
) (string, error) {
	ctx, cancel := context.WithDeadline(ctx, content.WriteUntil)
	defer cancel()

	nuid, err := s.objects.Put(ctx, content.ObjectName, data)
	if err != nil {
		return "", fmt.Errorf("write content: %w", err)
	}

	stored, err := s.objects.Get(ctx, content.ObjectName, nuid, content.Size)
	if err != nil {
		return "", fmt.Errorf("check content: %w", err)
	}

	if !bytes.Equal(stored, data) {
		return "", fmt.Errorf("check content: %w", workload.ErrContentDamaged)
	}

	return nuid, nil
}

// release cleans up after a failed write, and returns why the write failed. A
// failed cleanup only reaches the log: the sweep deletes the record once its
// time to write is over.
func (s *Service) release(ctx context.Context, content workload.Content, cause error) error {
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
func (s *Service) cleanUp(ctx context.Context, content workload.Content) error {
	return errors.Join(s.records.DiscardContent(ctx, content.ID, s.now()))
}
