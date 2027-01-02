// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

const (
	logBucket = "AFAKT_LOGS"
	logStream = "OBJ_" + logBucket
	logChunks = "$O." + logBucket + ".C."
	logMeta   = "$O." + logBucket + ".M."
)

var (
	// ErrLogStoreFull means the bucket had no room for a segment.
	ErrLogStoreFull = errors.New("log store is full")

	// ErrLogStoreUnavailable means the log store could not serve a request.
	ErrLogStoreUnavailable = errors.New("log store is unavailable")

	// ErrLogDamaged means a segment is missing or differs from its record.
	ErrLogDamaged = errors.New("stored log segment is damaged")

	errLogLimit   = errors.New("logs_total must be positive")
	errLogStorage = errors.New("AFAKT_LOGS must use file storage and allow writes")
)

// LogSegments stores immutable segments in JetStream. Operations reopen the
// bucket, so a temporary outage does not require a new adapter.
type LogSegments struct{ bus busnats.Bus }

// LogSegment identifies a confirmed segment and records the digest of its bytes.
type LogSegment struct {
	Key    string
	Digest string
}

// OpenLogSegments provisions the log bucket with the logs_total limit in bytes.
// Use busnats.DefaultLogsTotal for the default.
func OpenLogSegments(ctx context.Context, bus busnats.Bus, logsTotal int64) (LogSegments, error) {
	segments := LogSegments{bus: bus}
	if logsTotal <= 0 {
		return segments, errLogLimit
	}

	err := bus.EnableStreams()
	if err != nil {
		return segments, fmt.Errorf("%w: %w", ErrLogStoreUnavailable, err)
	}

	client, err := bus.JetStream()
	if err != nil {
		return segments, logStoreError("use JetStream for", err)
	}

	return segments, ensureLogBucket(ctx, client, logsTotal)
}

func ensureLogBucket(ctx context.Context, client jetstream.JetStream, limit int64) error {
	stream, err := client.Stream(ctx, logStream)
	if errors.Is(err, jetstream.ErrStreamNotFound) {
		return createLogBucket(ctx, client, limit)
	}

	if err != nil {
		return logStoreError("open", err)
	}

	cfg := stream.CachedInfo().Config
	if cfg.Storage != jetstream.FileStorage || cfg.Sealed {
		return fmt.Errorf("%w: %w", ErrLogStoreUnavailable, errLogStorage)
	}

	if cfg.MaxBytes == limit && cfg.MaxAge == 0 && cfg.Discard == jetstream.DiscardNew {
		return nil
	}

	// Retain the bucket's copies and placement when changing the limit.
	cfg.MaxBytes, cfg.MaxAge, cfg.Discard = limit, 0, jetstream.DiscardNew

	_, err = client.UpdateStream(ctx, cfg)
	if err != nil {
		return logStoreError("update", err)
	}

	return nil
}

func createLogBucket(ctx context.Context, client jetstream.JetStream, limit int64) error {
	var cfg jetstream.ObjectStoreConfig

	cfg.Bucket, cfg.Storage = logBucket, jetstream.FileStorage
	cfg.MaxBytes, cfg.Replicas = limit, busnats.ClusterCopies

	_, err := client.CreateObjectStore(ctx, cfg)
	if busnats.SingleServer(err) {
		cfg.Replicas = 1
		_, err = client.CreateObjectStore(ctx, cfg)
	}

	if err != nil {
		return logStoreError("create", err)
	}

	return nil
}

func logStoreError(action string, err error) error {
	if isStoreFull(err) {
		return ErrLogStoreFull
	}

	detail := busnats.StreamError(action+" "+logBucket, err)

	return fmt.Errorf("%w: %w", ErrLogStoreUnavailable, detail)
}

// Put writes a segment at a fresh key so a replacement can be confirmed before
// the caller deletes the previous segment.
func (s LogSegments) Put(ctx context.Context, data []byte) (LogSegment, error) {
	store, err := s.open(ctx)
	if err != nil {
		return LogSegment{}, err
	}

	var meta jetstream.ObjectMeta

	meta.Name = rand.Text()

	_, err = store.Put(ctx, meta, bytes.NewReader(data))
	if err != nil {
		return LogSegment{}, logStoreError("write", err)
	}

	return LogSegment{Key: meta.Name, Digest: domain.Digest(data)}, nil
}

// Get returns the whole segment after verifying it against the recorded digest.
func (s LogSegments) Get(ctx context.Context, segment LogSegment) ([]byte, error) {
	store, err := s.open(ctx)
	if err != nil {
		return nil, err
	}

	data, err := store.GetBytes(ctx, segment.Key)
	switch {
	case errors.Is(err, jetstream.ErrObjectNotFound),
		errors.Is(err, jetstream.ErrDigestMismatch),
		errors.Is(err, jetstream.ErrInvalidDigestFormat),
		errors.Is(err, jetstream.ErrBadObjectMeta):
		return nil, ErrLogDamaged
	case err != nil:
		return nil, logStoreError("read", err)
	case domain.Digest(data) != segment.Digest:
		return nil, ErrLogDamaged
	}

	return data, nil
}

// Remove purges the segment without writing a marker that would need room in
// the bucket. Purging metadata last lets a retry find the chunks after a failure.
func (s LogSegments) Remove(ctx context.Context, key string) error {
	store, err := s.open(ctx)
	if err != nil {
		return err
	}

	info, err := store.GetInfo(ctx, key, jetstream.GetObjectInfoShowDeleted())
	if errors.Is(err, jetstream.ErrObjectNotFound) {
		return nil
	}

	if err != nil {
		return logStoreError("read", err)
	}

	chunks := logChunks + info.NUID

	err = oneSubject(chunks)
	if err != nil {
		return ErrLogDamaged
	}

	stream, err := store.client.Stream(ctx, logStream)
	if err != nil {
		return logStoreError("open", err)
	}

	for _, subject := range []string{chunks, logMeta + base64.URLEncoding.EncodeToString([]byte(key))} {
		err := stream.Purge(ctx, jetstream.WithPurgeSubject(subject))
		if err != nil {
			return logStoreError("remove from", err)
		}
	}

	return nil
}

type logStore struct {
	jetstream.ObjectStore

	client busnats.Client
}

func (s LogSegments) open(ctx context.Context) (logStore, error) {
	client, err := s.bus.JetStream()
	if err != nil {
		return logStore{}, logStoreError("use JetStream for", err)
	}

	store, err := client.ObjectStore(ctx, logBucket)
	if err != nil {
		return logStore{}, logStoreError("open", err)
	}

	return logStore{ObjectStore: store, client: client}, nil
}
