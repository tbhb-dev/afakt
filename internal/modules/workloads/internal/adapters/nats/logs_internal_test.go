// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/nats-io/nats.go/jetstream"

	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

func TestLogSegmentsLeaveRoomForContentAndEvents(t *testing.T) {
	t.Parallel()

	const logsTotal = 128 << 10

	ctx := limit(t)
	bus, err := busnats.StartWithLogsTotal(t.TempDir(), logsTotal)
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	logs, err := OpenLogSegments(ctx, bus, logsTotal)
	requireOK(t, err)
	content, err := Open(ctx, bus)
	requireOK(t, err)
	client, err := bus.JetStream()
	requireOK(t, err)
	setupSharingStreams(ctx, t, client)

	payload := bytes.Repeat([]byte("l"), 40<<10)
	old, err := logs.Put(ctx, payload)
	requireOK(t, err)

	for range 2 {
		_, err := logs.Put(ctx, payload)
		requireOK(t, err)
	}

	fillLogBucket(ctx, t, logs)
	checkLogSegment(t, logs, old, payload)

	_, err = content.Put(ctx, prefix+"input", []byte("workload input"))
	requireOK(t, err)

	for _, subject := range []string{"afakt.events.test", "afakt.external.test"} {
		_, err := client.Publish(ctx, subject, []byte("change"))
		requireOK(t, err)
	}

	requireOK(t, logs.Remove(ctx, old.Key))
	requireOK(t, logs.Remove(ctx, old.Key))

	_, err = logs.Put(ctx, payload)
	requireOK(t, err)
}

func setupSharingStreams(ctx context.Context, t *testing.T, client busnats.Client) {
	t.Helper()

	for _, event := range []struct {
		name, subject string
		size          int64
	}{
		{"AFAKT_EVENTS", "afakt.events.test", busnats.EventsMaxBytes},
		{"AFAKT_EXTERNAL_EVENTS", "afakt.external.test", busnats.ExternalEventsMaxBytes},
	} {
		var cfg jetstream.StreamConfig

		cfg.Name, cfg.Subjects, cfg.MaxBytes = event.name, []string{event.subject}, event.size
		cfg.Storage = jetstream.FileStorage
		requireOK(t, busnats.EnsureStream(ctx, client, cfg))
	}

	stream, err := client.Stream(ctx, contentStream)
	if err != nil {
		t.Fatal(err)

		return
	}

	cfg := stream.CachedInfo().Config
	cfg.MaxBytes = 16 << 10
	_, err = client.UpdateStream(ctx, cfg)
	requireOK(t, err)
}

// fillLogBucket uses the remaining room until even a metadata-only write is refused.
func fillLogBucket(ctx context.Context, t *testing.T, logs LogSegments) {
	t.Helper()

	var unconfirmed LogSegment

	for range 64 {
		ref, err := logs.Put(ctx, nil)
		if errors.Is(err, ErrLogStoreFull) && ref == unconfirmed {
			return
		}

		requireOK(t, err)
	}

	t.Fatal("the log bucket never refused a write")
}

func TestLogSegmentIntegrity(t *testing.T) {
	t.Parallel()

	ctx := limit(t)
	bus, err := busnats.Start(t.TempDir())
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	logs, err := OpenLogSegments(ctx, bus, busnats.DefaultLogsTotal)
	requireOK(t, err)

	old, err := logs.Put(ctx, []byte("first line\n"))
	requireOK(t, err)
	next, err := logs.Put(ctx, []byte("first line\nsecond line\n"))
	requireOK(t, err)

	checkLogSegment(t, logs, old, []byte("first line\n"))
	checkLogSegment(t, logs, next, []byte("first line\nsecond line\n"))

	wrong := LogSegment{Key: old.Key, Digest: next.Digest}

	data, err := logs.Get(ctx, wrong)
	if !errors.Is(err, ErrLogDamaged) || data != nil {
		t.Fatalf("wrong digest: got %d bytes and %v", len(data), err)
	}

	requireOK(t, logs.Remove(ctx, old.Key))

	data, err = logs.Get(ctx, old)
	if !errors.Is(err, ErrLogDamaged) || data != nil {
		t.Fatalf("removed segment: got %d bytes and %v", len(data), err)
	}

	checkLogSegment(t, logs, next, []byte("first line\nsecond line\n"))
}

func TestLogSegmentsUseBucketWhenItReturns(t *testing.T) {
	t.Parallel()

	ctx := limit(t)
	bus, err := busnats.Start(t.TempDir())
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	logs, err := OpenLogSegments(ctx, bus, busnats.DefaultLogsTotal)
	requireOK(t, err)
	client, err := bus.JetStream()
	requireOK(t, err)
	requireOK(t, client.DeleteObjectStore(ctx, logBucket))

	var unconfirmed LogSegment

	payload := []byte("log")

	ref, err := logs.Put(ctx, payload)
	if !errors.Is(err, ErrLogStoreUnavailable) || ref != unconfirmed {
		t.Fatalf("missing bucket: got %+v and %v", ref, err)
	}

	_, err = OpenLogSegments(ctx, bus, busnats.DefaultLogsTotal)
	requireOK(t, err)
	ref, err = logs.Put(ctx, payload)
	requireOK(t, err)

	const smallerLimit = 128 << 10

	_, err = OpenLogSegments(ctx, bus, smallerLimit)
	requireOK(t, err)

	stream, err := client.Stream(ctx, logStream)
	if err != nil {
		t.Fatal(err)

		return
	}

	cfg := stream.CachedInfo().Config
	if cfg.MaxBytes != smallerLimit || cfg.Replicas != 1 {
		t.Fatalf("after resize: maximum %d, copies %d", cfg.MaxBytes, cfg.Replicas)
	}

	checkLogSegment(t, logs, ref, payload)
}

func checkLogSegment(t *testing.T, logs LogSegments, segment LogSegment, want []byte) {
	t.Helper()

	got, err := logs.Get(limit(t), segment)
	requireOK(t, err)

	if !bytes.Equal(got, want) {
		t.Fatalf("read %d bytes, want %d", len(got), len(want))
	}
}
