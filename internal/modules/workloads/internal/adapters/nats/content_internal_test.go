// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

func TestOpenRepairsBucket(t *testing.T) {
	t.Parallel()

	store := newSwept(t)
	ctx := limit(t)
	name := prefix + "before-repair"
	data := []byte("workload output")
	nuid, err := store.objects.Put(ctx, name, data)
	requireOK(t, err)

	client, err := store.objects.bus.JetStream()
	requireOK(t, err)

	stream, err := client.Stream(ctx, contentStream)
	if err != nil {
		t.Fatal(err)

		return
	}

	cfg := stream.CachedInfo().Config
	cfg.MaxBytes, cfg.MaxAge, cfg.Discard = contentBytes/2, time.Hour, jetstream.DiscardOld
	_, err = client.UpdateStream(ctx, cfg)
	requireOK(t, err)

	objects, err := Open(ctx, store.objects.bus)
	requireOK(t, err)

	bucket, err := objects.open(ctx)
	if err != nil {
		t.Fatal(err)

		return
	}

	settings, err := contentSettings(ctx, bucket.ObjectStore)
	requireOK(t, err)
	requireOK(t, checkContentSettings(settings, 1))

	got, err := objects.Get(ctx, name, nuid, int64(len(data)))
	requireOK(t, err)

	if string(got) != string(data) {
		t.Errorf("after repair: got %q, want %q", got, data)
	}
}

func TestContentSettingsChecks(t *testing.T) {
	t.Parallel()

	var correct jetstream.StreamConfig

	correct.Storage, correct.Replicas = jetstream.FileStorage, 1
	correct.MaxBytes, correct.Discard = contentBytes, jetstream.DiscardNew

	for name, test := range map[string]struct {
		change func(*jetstream.StreamConfig)
		want   error
	}{
		"memory":   {func(cfg *jetstream.StreamConfig) { cfg.Storage = jetstream.MemoryStorage }, errContentStorage},
		"sealed":   {func(cfg *jetstream.StreamConfig) { cfg.Sealed = true }, errContentSealed},
		"replicas": {func(cfg *jetstream.StreamConfig) { cfg.Replicas++ }, errContentCopies},
		"size":     {func(cfg *jetstream.StreamConfig) { cfg.MaxBytes-- }, errContentLimit},
		"age":      {func(cfg *jetstream.StreamConfig) { cfg.MaxAge = time.Hour }, errContentAge},
		"discard":  {func(cfg *jetstream.StreamConfig) { cfg.Discard = jetstream.DiscardOld }, errContentDiscard},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfg := correct
			test.change(&cfg)

			err := checkContentSettings(cfg, correct.Replicas)
			if !errors.Is(err, test.want) {
				t.Errorf("got %v, want %v", err, test.want)
			}
		})
	}
}

func TestOpenReturnsStoreOnSetupFailure(t *testing.T) {
	t.Parallel()

	bus, err := busnats.Start(t.TempDir())
	requireOK(t, err)
	t.Cleanup(bus.Stop)
	requireOK(t, bus.EnableStreams())

	client, err := bus.JetStream()
	requireOK(t, err)

	var cfg jetstream.ObjectStoreConfig

	cfg.Bucket, cfg.Storage = contentBucket, jetstream.MemoryStorage

	ctx := limit(t)
	_, err = client.CreateObjectStore(ctx, cfg)
	requireOK(t, err)

	objects, err := Open(ctx, bus)
	if !errors.Is(err, errContentStorage) || !errors.Is(err, workloads.ErrContentStoreUnavailable) {
		t.Fatalf("Open with an invalid bucket: got %v", err)
	}

	requireOK(t, client.DeleteObjectStore(ctx, contentBucket))

	_, err = objects.Put(ctx, "output", nil)
	if !errors.Is(err, workloads.ErrContentStoreUnavailable) {
		t.Errorf("Put without the bucket: got %v", err)
	}

	_, err = Open(ctx, bus)
	requireOK(t, err)

	_, err = objects.Put(ctx, "output", []byte("recovered"))
	requireOK(t, err)
}

func TestContentErrorHidesRemoteText(t *testing.T) {
	t.Parallel()

	const address = "192.0.2.10:4222"

	var remote jetstream.APIError

	remote.ErrorCode = storeFailed
	remote.Description = noRoom + " at " + address
	err := contentError("write "+contentBucket, &remote)

	if !errors.Is(err, workloads.ErrContentStoreFull) {
		t.Errorf("got %v, want store full", err)
	}

	if strings.Contains(err.Error(), address) || strings.Contains(err.Error(), noRoom) {
		t.Errorf("the error repeats the remote description: %v", err)
	}
}
