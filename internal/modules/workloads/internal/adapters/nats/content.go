// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

const (
	contentBucket = "AFAKT_CONTENT"
	contentBytes  = busnats.ContentMaxBytes
)

// Open starts JetStream and sets up the workload content bucket. It returns a
// usable store even if setup fails, so the caller can log the error and continue.
// Store operations reopen the bucket on each call.
func Open(ctx context.Context, bus busnats.Bus) (Objects, error) {
	store := Objects{bus: bus}

	err := bus.EnableStreams()
	if err != nil {
		return store, fmt.Errorf("%w: %w", workloads.ErrContentStoreUnavailable, err)
	}

	client, err := bus.JetStream()
	if err == nil {
		err = ensureContent(ctx, client)
	}

	if err != nil {
		return store, fmt.Errorf("%w: %w", workloads.ErrContentStoreUnavailable, err)
	}

	return store, nil
}

func ensureContent(ctx context.Context, client jetstream.JetStream) error {
	store, err := client.ObjectStore(ctx, contentBucket)
	if errors.Is(err, jetstream.ErrBucketNotFound) {
		return createContent(ctx, client)
	}

	if err != nil {
		return busnats.StreamError("open "+contentBucket, err)
	}

	cfg, err := contentSettings(ctx, store)
	if err != nil {
		return err
	}

	err = checkContentSettings(cfg, cfg.Replicas)
	if !errors.Is(err, errContentLimit) && !errors.Is(err, errContentAge) &&
		!errors.Is(err, errContentDiscard) {
		return err
	}

	// Keep the stream name, copies and placement that JetStream returned.
	cfg.MaxBytes, cfg.MaxAge, cfg.Discard = contentBytes, 0, jetstream.DiscardNew

	stream, err := client.UpdateStream(ctx, cfg)
	if err != nil {
		return busnats.StreamError("update "+contentBucket+" MaxBytes, MaxAge or Discard", err)
	}

	return checkContentSettings(stream.CachedInfo().Config, cfg.Replicas)
}

func contentSettings(
	ctx context.Context, store jetstream.ObjectStore,
) (jetstream.StreamConfig, error) {
	status, err := store.Status(ctx)
	if err != nil {
		return jetstream.StreamConfig{}, busnats.StreamError("read "+contentBucket+" status", err)
	}

	// The bucket interface omits the byte limit and what happens at that limit.
	bucket, ok := status.(*jetstream.ObjectBucketStatus)
	if !ok {
		return jetstream.StreamConfig{}, errContentStatus
	}

	return bucket.StreamInfo().Config, nil
}

func checkContentSettings(got jetstream.StreamConfig, copies int) error {
	switch {
	case got.Storage != jetstream.FileStorage:
		return errContentStorage
	case got.Sealed:
		return errContentSealed
	case got.Replicas < 1 || got.Replicas != copies:
		return errContentCopies
	case got.MaxBytes != contentBytes:
		return errContentLimit
	case got.MaxAge != 0:
		return errContentAge
	case got.Discard != jetstream.DiscardNew:
		return errContentDiscard
	}

	return nil
}

var (
	errContentStatus  = errors.New(contentBucket + " status has no stream settings")
	errContentStorage = errors.New(contentBucket + " Storage must be file")
	errContentSealed  = errors.New(contentBucket + " is sealed")
	errContentCopies  = errors.New("unexpected " + contentBucket + " Replicas")
	errContentLimit   = errors.New(contentBucket + " MaxBytes must be 512 MiB")
	errContentAge     = errors.New(contentBucket + " MaxAge must be zero")
	errContentDiscard = errors.New(contentBucket + " Discard must refuse new writes")
)

func createContent(ctx context.Context, client jetstream.JetStream) error {
	var cfg jetstream.ObjectStoreConfig

	cfg.Bucket, cfg.Storage = contentBucket, jetstream.FileStorage
	cfg.MaxBytes, cfg.Replicas = contentBytes, busnats.ClusterCopies

	store, err := client.CreateObjectStore(ctx, cfg)
	if busnats.SingleServer(err) {
		cfg.Replicas = 1
		store, err = client.CreateObjectStore(ctx, cfg)
	}

	if err != nil {
		return busnats.StreamError("create "+contentBucket, err)
	}

	got, err := contentSettings(ctx, store)
	if err != nil {
		return err
	}

	return checkContentSettings(got, cfg.Replicas)
}
