// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package nats publishes the module's events to the stream for external events, which it
// also sets up.
package nats

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	eventsv1 "go.tbhb.dev/afakt/api/events/v1"
	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

// Stream is the name of the stream for events from outside afakt.
const Stream = "AFAKT_EXTERNAL_EVENTS"

const (
	subjects = "afakt.external.>"
	maxAge   = 72 * time.Hour
	maxBytes = nats.ExternalEventsMaxBytes
	// An event has at most 8 KiB, and the limit counts its NATS headers too.
	maxMessage = 9 << 10
	repeats    = 2 * time.Minute

	system = "github" // A part of the subject.
)

// SetUp turns on streams, and creates the stream for external events or updates it.
func SetUp(ctx context.Context, bus nats.Bus) error {
	err := bus.EnableStreams()
	if err != nil {
		return fmt.Errorf("set up %s: %w", Stream, err)
	}

	client, err := bus.JetStream()
	if err != nil {
		return fmt.Errorf("set up %s: %w", Stream, err)
	}

	var cfg jetstream.StreamConfig

	cfg.Name, cfg.Subjects = Stream, []string{subjects}
	cfg.MaxAge, cfg.MaxBytes, cfg.MaxMsgSize = maxAge, maxBytes, maxMessage
	cfg.Discard, cfg.Duplicates = jetstream.DiscardOld, repeats
	cfg.Storage = jetstream.FileStorage

	err = nats.EnsureStream(ctx, client, cfg)
	if err != nil {
		return fmt.Errorf("set up %s: %w", Stream, err)
	}

	return nil
}

// Publish returns once the stream for external events has changed. A repeat that NATS
// recognizes is a success too.
func Publish(ctx context.Context, bus nats.Bus, webhook github.Webhook) error {
	message := eventsv1.ExternalPullChanged{
		Specversion: eventsv1.ExternalPullChangedSpecversionN10, Id: webhook.ID,
		Source: eventsv1.ExternalPullChangedSource("https://github.com"),
		Type:   eventsv1.ExternalPullChangedType("dev.afakt.external." + webhook.Kind + ".changed"),
		Time:   webhook.Time.UTC().Format(time.RFC3339),
		Data: eventsv1.ExternalPullData{
			Kind: eventsv1.ExternalPullDataKind(webhook.Kind), Id: webhook.Record,
			RepositoryID: webhook.RepositoryID, Version: webhook.Version, ChangedAt: nil,
		},
	}
	if !webhook.ChangedAt.IsZero() {
		message.Data.ChangedAt = new(webhook.ChangedAt.UTC().Format(time.RFC3339))
	}

	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode an external event: %w", err)
	}

	client, err := bus.JetStream()
	if err != nil {
		return fmt.Errorf("publish to %s: %w", Stream, err)
	}

	subject := "afakt.external." + system + "." + webhook.RepositoryID + "." + webhook.Kind

	_, err = client.Publish(ctx, subject, body, jetstream.WithMsgID(webhook.ID),
		jetstream.WithExpectStream(Stream), jetstream.WithRetryAttempts(0))
	if err != nil {
		return nats.StreamError("publish to "+Stream, err)
	}

	return nil
}
