// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// The stream for events from outside afakt, such as webhooks.
const (
	externalStream   = "AFAKT_EXTERNAL_EVENTS"
	externalSubjects = "afakt.external.>"
	externalAge      = 72 * time.Hour
	externalBytes    = 64 << 20
	// An event has at most 8 KiB, and the limit counts its NATS headers too.
	externalMessage = 9 << 10
	externalRepeats = 2 * time.Minute

	clusterCopies = 3
	// NATS's own text: "replicas > 1 not supported in non-clustered mode".
	replicasNotSupported jetstream.ErrorCode = 10074
)

// What JetStream may use in the embedded server.
const (
	embeddedDisk   = 1 << 30
	embeddedMemory = 32 << 20
)

var _ error = (*jetstream.APIError)(nil) // errortype: NATS returns it as a pointer.

// EnsureStreams creates the stream for external events, or brings its settings up to date.
// It first turns on JetStream in the embedded server, so call it only once.
func (b Bus) EnsureStreams(ctx context.Context) error {
	// Not in the options of the start: NATS would only log a fault in the folder.
	if b.srv != nil {
		var cfg server.JetStreamConfig

		cfg.StoreDir, cfg.MaxStore, cfg.MaxMemory = b.folder, embeddedDisk, embeddedMemory
		cfg.SyncAlways = true

		err := b.srv.EnableJetStream(&cfg)
		if err != nil {
			return fmt.Errorf("stream %s: turn on JetStream in %s: %w",
				externalStream, b.folder, err)
		}
	}

	err := b.ensureExternal(ctx)
	if err != nil {
		return fmt.Errorf("stream %s: %w", externalStream, err)
	}

	return nil
}

// ReportNoStream reports err, with which EnsureStreams failed.
func ReportNoStream(ctx context.Context, reporter faults.Reporter, err error) {
	reporter.Report(ctx, faults.Report{
		Fault: faults.EventStreamUnavailable, Subject: externalStream, State: faults.Unresolved,
		Since: time.Now(), Tries: 1, LastError: err.Error(), Source: "start the server",
	})
}

func (b Bus) ensureExternal(ctx context.Context) error {
	client, err := jetstream.New(b.conn)
	if err != nil {
		return fmt.Errorf("use JetStream: %w", err)
	}

	var cfg jetstream.StreamConfig

	cfg.Name, cfg.Subjects = externalStream, []string{externalSubjects}
	cfg.MaxAge, cfg.MaxBytes, cfg.MaxMsgSize = externalAge, externalBytes, externalMessage
	cfg.Discard, cfg.Duplicates = jetstream.DiscardOld, externalRepeats
	cfg.Storage = jetstream.FileStorage

	existing, err := client.Stream(ctx, externalStream)
	if errors.Is(err, jetstream.ErrStreamNotFound) {
		return createStream(ctx, client, cfg)
	}

	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	// Never ask for more copies of an existing stream. A single server of version 2.11.8
	// accepts that, and loses the stream at its next restart (tried on 2026-12-28).
	cfg.Replicas = existing.CachedInfo().Config.Replicas

	_, err = client.UpdateStream(ctx, cfg)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}

	return nil
}

// createStream asks for the copies that a cluster keeps, and takes one from a single server.
func createStream(
	ctx context.Context, client jetstream.JetStream, cfg jetstream.StreamConfig,
) error {
	cfg.Replicas = clusterCopies

	_, err := client.CreateStream(ctx, cfg)

	refused, ok := errors.AsType[*jetstream.APIError](err)
	if ok && refused.ErrorCode == replicasNotSupported {
		cfg.Replicas = 1
		_, err = client.CreateStream(ctx, cfg)
	}

	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	return nil
}
