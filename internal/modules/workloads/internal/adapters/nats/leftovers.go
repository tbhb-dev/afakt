// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// objectMessage is one message of the object store: its place and when it came.
type objectMessage struct {
	Sequence uint64
	At       time.Time
}

// chunk is one message with bytes of an object.
type chunk struct {
	objectMessage

	NUID string
}

// metadata is the message that names an object and its bytes. A deleted one is
// a delete marker.
type metadata struct {
	objectMessage

	Name, NUID string
	Deleted    bool
}

// messages reads and removes the messages below the objects. A failed or timed
// out write leaves chunks that no metadata names, and no list of objects has them.
type messages interface {
	// walkMetadata hands every metadata message after the sequence to page, in
	// bounded pages and oldest first. It fails unless it reaches the end.
	walkMetadata(ctx context.Context, after uint64, page func([]metadata)) error
	// walkChunks hands every chunk message to page, likewise.
	walkChunks(ctx context.Context, page func([]chunk)) error
	// newestChunk returns the newest chunk of one NUID, if it has any.
	newestChunk(ctx context.Context, nuid string) (objectMessage, bool, error)
	// newestMetadata returns the newest metadata message of one name, if it has one.
	newestMetadata(ctx context.Context, name string) (objectMessage, bool, error)
	// purgeChunks removes the chunks of exactly this NUID, up to and with through.
	purgeChunks(ctx context.Context, nuid string, through uint64) error
	// purgeMetadata removes the metadata of exactly this name, up to and with through.
	purgeMetadata(ctx context.Context, name string, through uint64) error
}

// named is what the sweep has read of the metadata.
type named struct {
	live map[string]bool // The NUIDs that metadata names.
	last uint64          // The sequence of the newest message read.
}

func (n *named) add(page []metadata) {
	for _, entry := range page {
		if !entry.Deleted {
			n.live[entry.NUID] = true
		}

		n.last = max(n.last, entry.Sequence)
	}
}

func (s sweep) old(message objectMessage) bool {
	return message.At.Before(s.before)
}

// RemoveLeftovers removes unrecorded objects of prefix and chunks without
// metadata, strictly older than before. Changed or unreadable objects stay.
func (o Objects) RemoveLeftovers(
	ctx context.Context, prefix string, before time.Time, recorded app.Recorded,
) error {
	cleanup := sweep{objects: o, before: before, recorded: recorded}

	return cleanup.remove(ctx, prefix)
}

type sweep struct {
	objects  messages
	before   time.Time
	recorded app.Recorded
}

func (s sweep) remove(ctx context.Context, prefix string) error {
	var forgotten []metadata

	names := named{live: map[string]bool{}, last: 0}

	err := s.objects.walkMetadata(ctx, 0, func(page []metadata) {
		names.add(page)

		for _, entry := range page {
			// Another database's objects can share the store, and only its
			// records say what they are.
			if s.old(entry.objectMessage) && strings.HasPrefix(entry.Name, prefix) {
				forgotten = append(forgotten, entry)
			}
		}
	})
	if err != nil {
		return errors.Join(err)
	}

	var failed failures

	for _, entry := range forgotten {
		failed.add("remove the leftover", entry.Name, s.removeForgotten(ctx, entry))
	}

	orphans, err := s.orphans(ctx, names.live)

	for _, nuid := range orphans {
		failed.add("remove the leftover chunks of", nuid, s.removeOrphan(ctx, &names, nuid))
	}

	return errors.Join(append(failed.errs, err)...)
}

// removeForgotten removes an object whose record is gone, such as one of a
// writer that was too late.
func (s sweep) removeForgotten(ctx context.Context, entry metadata) error {
	object, err := s.stillForgotten(ctx, entry)
	if err != nil || !object.forgotten {
		return errors.Join(err)
	}

	if object.has {
		err = s.objects.purgeChunks(ctx, entry.NUID, object.newest.Sequence)
		if err != nil {
			return fmt.Errorf("remove leftover chunks: %w", err)
		}
	}

	return errors.Join(s.objects.purgeMetadata(ctx, entry.Name, entry.Sequence))
}

// leftover is what the sweep found of an object's chunks, and whether it goes.
type leftover struct {
	newest         objectMessage
	has, forgotten bool
}

// stillForgotten says whether an object still has no record, hasn't changed and
// is old.
func (s sweep) stillForgotten(ctx context.Context, entry metadata) (leftover, error) {
	var object leftover

	found, err := s.recorded(ctx, entry.Name, entry.NUID)
	if err != nil || found {
		return object, errors.Join(err)
	}

	object.newest, object.has, err = s.objects.newestChunk(ctx, entry.NUID)
	if err != nil || object.has && !s.old(object.newest) {
		return object, errors.Join(err)
	}

	newest, named, err := s.objects.newestMetadata(ctx, entry.Name)
	if err != nil || !named || newest.Sequence != entry.Sequence {
		return object, errors.Join(err)
	}

	found, err = s.recorded(ctx, entry.Name, entry.NUID)
	object.forgotten = err == nil && !found

	return object, errors.Join(err)
}

// orphans returns the NUIDs of chunks that no metadata named.
func (s sweep) orphans(ctx context.Context, live map[string]bool) ([]string, error) {
	var orphans []string

	seen := map[string]bool{}

	err := s.objects.walkChunks(ctx, func(page []chunk) {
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

// removeOrphan removes the chunks of one NUID if its newest is older than the cutoff.
// Right before, it reads that, the new metadata and the record again.
func (s sweep) removeOrphan(ctx context.Context, names *named, nuid string) error {
	newest, has, err := s.objects.newestChunk(ctx, nuid)
	if err != nil || !has || !s.old(newest) {
		return errors.Join(err)
	}

	err = s.objects.walkMetadata(ctx, names.last, names.add)
	if err != nil || names.live[nuid] {
		return errors.Join(err)
	}

	found, err := s.recorded(ctx, "", nuid)
	if err != nil || found {
		return errors.Join(err)
	}

	return errors.Join(s.objects.purgeChunks(ctx, nuid, newest.Sequence))
}

// failures keeps one error for each cause, with the first content that met it.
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
