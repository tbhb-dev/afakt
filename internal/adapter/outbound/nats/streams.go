// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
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
	embeddedDisk   = 1<<40 + 2<<30
	embeddedMemory = 32 << 20
)

var _ error = (*jetstream.APIError)(nil) // errortype: NATS returns it as a pointer.

// StreamErrors holds the failures of the two independent startup operations.
// A failure of JetStream itself appears only under Events.
type StreamErrors struct {
	Events, Content error
}

// EnsureStreams sets up the event stream and the workload content store. Each gets
// its own time limit. Call it only once, as it turns on the embedded JetStream.
func (b Bus) EnsureStreams(ctx context.Context, limit time.Duration) StreamErrors {
	var failed StreamErrors

	// Not in the options of the start: NATS would only log a fault in the folder.
	if b.srv != nil {
		var cfg server.JetStreamConfig

		cfg.StoreDir, cfg.MaxStore, cfg.MaxMemory = b.folder, embeddedDisk, embeddedMemory
		cfg.SyncAlways = true

		err := b.srv.EnableJetStream(&cfg)
		if err != nil {
			failed.Events = fmt.Errorf("turn on JetStream in %s: %w", b.folder, err)

			return failed
		}
	}

	client, err := jetstream.New(b.conn)
	if err != nil {
		failed.Events = streamError("use JetStream", err)

		return failed
	}

	events, stop := context.WithTimeout(ctx, limit)
	failed.Events = ensureExternal(events, client)

	stop()

	if errors.Is(failed.Events, nats.ErrNoResponders) ||
		errors.Is(failed.Events, jetstream.ErrJetStreamNotEnabled) ||
		errors.Is(failed.Events, jetstream.ErrJetStreamNotEnabledForAccount) {
		return failed
	}

	content, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	failed.Content = ensureContent(content, client)

	return failed
}

// Report sends one report for each failure at startup.
func (failed StreamErrors) Report(ctx context.Context, reporter faults.Reporter) {
	report := func(fault faults.Fault, subject string, err error) {
		if err != nil {
			reporter.Report(ctx, faults.Report{
				Fault: fault, Subject: subject, State: faults.Unresolved,
				Since: time.Now(), Tries: 1, LastError: err.Error(), Source: "start the server",
			})
		}
	}

	report(faults.EventStreamUnavailable, externalStream, failed.Events)
	report(faults.ContentStoreUnavailable, contentBucket, failed.Content)
}

var errStreamRequest = errors.New("NATS request failed")

// Keep addresses and descriptions from a remote server out of both log entries.
func streamError(action string, err error) error {
	for _, safe := range []error{
		nats.ErrNoResponders, jetstream.ErrNoStreamResponse, jetstream.ErrJetStreamNotEnabled,
		jetstream.ErrJetStreamNotEnabledForAccount, context.DeadlineExceeded, context.Canceled,
	} {
		if errors.Is(err, safe) {
			return fmt.Errorf("%s: %w", action, safe)
		}
	}

	if api, ok := errors.AsType[*jetstream.APIError](err); ok {
		return fmt.Errorf("%s: %w (code %d)", action, errStreamRequest, api.ErrorCode)
	}

	return fmt.Errorf("%s: %w", action, errStreamRequest)
}

func ensureExternal(ctx context.Context, client jetstream.JetStream) error {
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
		return streamError("read "+externalStream, err)
	}

	// Never ask for more copies of an existing stream. A single server of version 2.11.8
	// accepts that, and loses the stream at its next restart (tried on 2026-12-28).
	cfg.Replicas = existing.CachedInfo().Config.Replicas

	_, err = client.UpdateStream(ctx, cfg)
	if err != nil {
		return streamError("update "+externalStream, err)
	}

	return nil
}

// createStream asks for the copies that a cluster keeps, and takes one from a single server.
func createStream(
	ctx context.Context, client jetstream.JetStream, cfg jetstream.StreamConfig,
) error {
	cfg.Replicas = clusterCopies

	_, err := client.CreateStream(ctx, cfg)

	if singleServer(err) {
		cfg.Replicas = 1
		_, err = client.CreateStream(ctx, cfg)
	}

	if err != nil {
		return streamError("create "+externalStream, err)
	}

	return nil
}

func singleServer(err error) bool {
	refused, ok := errors.AsType[*jetstream.APIError](err)

	return ok && refused.ErrorCode == replicasNotSupported
}
