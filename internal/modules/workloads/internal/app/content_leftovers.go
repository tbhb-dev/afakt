// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Message is one message of the object store: its place and when it came.
type Message struct {
	Sequence uint64
	At       time.Time
}

// Chunk is one message with bytes of an object.
type Chunk struct {
	Message

	NUID string
}

// Metadata is the message that names an object and its bytes. A deleted one is
// a delete marker.
type Metadata struct {
	Message

	Name, NUID string
	Deleted    bool
}

// Messages reads and removes the messages below the objects. A failed or timed
// out write leaves chunks that no metadata names, and no list of objects has them.
type Messages interface {
	// WalkMetadata hands every metadata message after the sequence to page, in
	// bounded pages and oldest first. It fails unless it reaches the end.
	WalkMetadata(ctx context.Context, after uint64, page func([]Metadata)) error
	// WalkChunks hands every chunk message to page, likewise.
	WalkChunks(ctx context.Context, page func([]Chunk)) error
	// NewestChunk returns the newest chunk of one NUID, if it has any.
	NewestChunk(ctx context.Context, nuid string) (Message, bool, error)
	// NewestMetadata returns the newest metadata message of one name, if it has one.
	NewestMetadata(ctx context.Context, name string) (Message, bool, error)
	// PurgeChunks removes the chunks of exactly this NUID, up to and with through.
	PurgeChunks(ctx context.Context, nuid string, through uint64) error
	// PurgeMetadata removes the metadata of exactly this name, up to and with through.
	PurgeMetadata(ctx context.Context, name string, through uint64) error
}

// named is what the sweep has read of the metadata.
type named struct {
	live map[string]bool // The NUIDs that metadata names.
	last uint64          // The sequence of the newest message read.
}

func (n *named) add(page []Metadata) {
	for _, metadata := range page {
		if !metadata.Deleted {
			n.live[metadata.NUID] = true
		}

		n.last = max(n.last, metadata.Sequence)
	}
}

func (s *Service) old(message Message) bool {
	return s.now().Sub(message.At) > workload.LeftoverAge
}

// leftovers removes what no record knows: first metadata without a record, then
// chunks without metadata. If anything changed or can't be read, it stays.
func (s *Service) leftovers(ctx context.Context) error {
	deployment, err := s.records.DeploymentID(ctx)
	if err != nil {
		return fmt.Errorf("look for leftovers: %w", err)
	}

	var forgotten []Metadata

	names := named{live: map[string]bool{}, last: 0}

	err = s.objects.WalkMetadata(ctx, 0, func(page []Metadata) {
		names.add(page)

		for _, metadata := range page {
			// Another database's objects can share the store, and only its
			// records say what they are.
			if s.old(metadata.Message) && strings.HasPrefix(metadata.Name, deployment+"/") {
				forgotten = append(forgotten, metadata)
			}
		}
	})
	if err != nil {
		return fmt.Errorf("look for leftovers: %w", err)
	}

	var failed failures

	for _, metadata := range forgotten {
		failed.add("remove the leftover", metadata.Name, s.removeForgotten(ctx, metadata))
	}

	orphans, err := s.orphans(ctx, names.live)

	for _, nuid := range orphans {
		failed.add("remove the leftover chunks of", nuid, s.removeOrphan(ctx, &names, nuid))
	}

	return errors.Join(append(failed.errs, err)...)
}

// removeForgotten removes an object whose record is gone, such as one of a
// writer that was too late.
func (s *Service) removeForgotten(ctx context.Context, metadata Metadata) error {
	object, err := s.stillForgotten(ctx, metadata)
	if err != nil || !object.forgotten {
		return errors.Join(err)
	}

	if object.has {
		err = s.objects.PurgeChunks(ctx, metadata.NUID, object.newest.Sequence)
		if err != nil {
			return fmt.Errorf("remove leftover chunks: %w", err)
		}
	}

	return errors.Join(s.objects.PurgeMetadata(ctx, metadata.Name, metadata.Sequence))
}

// leftover is what the sweep found of an object's chunks, and whether it goes.
type leftover struct {
	newest         Message
	has, forgotten bool
}

// stillForgotten says whether an object still has no record, hasn't changed and
// is old.
func (s *Service) stillForgotten(ctx context.Context, metadata Metadata) (leftover, error) {
	var object leftover

	found, err := s.records.HasContent(ctx, metadata.Name, metadata.NUID)
	if err != nil || found {
		return object, errors.Join(err)
	}

	object.newest, object.has, err = s.objects.NewestChunk(ctx, metadata.NUID)
	if err != nil || object.has && !s.old(object.newest) {
		return object, errors.Join(err)
	}

	newest, named, err := s.objects.NewestMetadata(ctx, metadata.Name)
	if err != nil || !named || newest.Sequence != metadata.Sequence {
		return object, errors.Join(err)
	}

	found, err = s.records.HasContent(ctx, metadata.Name, metadata.NUID)
	object.forgotten = err == nil && !found

	return object, errors.Join(err)
}

// orphans returns the NUIDs of chunks that no metadata named.
func (s *Service) orphans(ctx context.Context, live map[string]bool) ([]string, error) {
	var orphans []string

	seen := map[string]bool{}

	err := s.objects.WalkChunks(ctx, func(page []Chunk) {
		for _, chunk := range page {
			if !live[chunk.NUID] && !seen[chunk.NUID] {
				seen[chunk.NUID] = true
				orphans = append(orphans, chunk.NUID)
			}
		}
	})
	if err != nil {
		return nil, fmt.Errorf("look for leftover chunks: %w", err)
	}

	return orphans, nil
}

// removeOrphan removes the chunks of one NUID if its newest is over an hour old.
// Right before, it reads that, the new metadata and the record again.
func (s *Service) removeOrphan(ctx context.Context, names *named, nuid string) error {
	newest, has, err := s.objects.NewestChunk(ctx, nuid)
	if err != nil || !has || !s.old(newest) {
		return errors.Join(err)
	}

	err = s.objects.WalkMetadata(ctx, names.last, names.add)
	if err != nil || names.live[nuid] {
		return errors.Join(err)
	}

	found, err := s.records.HasContent(ctx, "", nuid)
	if err != nil || found {
		return errors.Join(err)
	}

	return errors.Join(s.objects.PurgeChunks(ctx, nuid, newest.Sequence))
}
