// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	eventsv1 "go.tbhb.dev/afakt/api/events/v1"
	"go.tbhb.dev/afakt/internal/domain/event"
)

// PublishExternal returns once the stream for external events has changed. A repeat that
// NATS recognizes is a success too.
func (b Bus) PublishExternal(ctx context.Context, changed event.External) error {
	message := eventsv1.ExternalPullChanged{
		Specversion: eventsv1.ExternalPullChangedSpecversionN10, Id: changed.ID,
		Source: eventsv1.ExternalPullChangedSource(changed.Source),
		Type:   eventsv1.ExternalPullChangedType("dev.afakt.external." + changed.Kind + ".changed"),
		Time:   changed.Time.UTC().Format(time.RFC3339),
		Data: eventsv1.ExternalPullData{
			Kind: eventsv1.ExternalPullDataKind(changed.Kind), Id: changed.Record,
			RepositoryID: changed.RepositoryID, InstallationID: nil,
			Version: changed.Version, ChangedAt: nil,
		},
	}
	if changed.InstallationID != "" {
		message.Data.InstallationID = &changed.InstallationID
	}

	if !changed.ChangedAt.IsZero() {
		message.Data.ChangedAt = new(changed.ChangedAt.UTC().Format(time.RFC3339))
	}

	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode an external event: %w", err)
	}

	client, err := jetstream.New(b.conn)
	if err == nil {
		subject := "afakt.external." + changed.System + "." + changed.RepositoryID + "." + changed.Kind
		_, err = client.Publish(ctx, subject, body, jetstream.WithMsgID(changed.ID),
			jetstream.WithExpectStream(externalStream), jetstream.WithRetryAttempts(0))
	}

	if err != nil {
		return streamError("publish to "+externalStream, err)
	}

	return nil
}
