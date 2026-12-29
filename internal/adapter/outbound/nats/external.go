// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/domain/event"
)

// envelope is a CloudEvent, as api/events/v1 defines it for an event from outside.
type envelope struct {
	SpecVersion string       `json:"specversion"`
	ID          string       `json:"id"`
	Source      string       `json:"source"`
	Type        string       `json:"type"`
	Time        string       `json:"time"`
	Data        externalData `json:"data"`
}

type externalData struct {
	Kind           string `json:"kind"`
	ID             string `json:"id"`
	RepositoryID   string `json:"repositoryId"`
	InstallationID string `json:"installationId,omitzero"`
	Version        string `json:"version"`
	ChangedAt      string `json:"changedAt,omitzero"`
}

// PublishExternal returns once the stream for external events has changed. A repeat that
// NATS recognizes is a success too.
func (b Bus) PublishExternal(ctx context.Context, changed event.External) error {
	message := envelope{
		SpecVersion: "1.0", ID: changed.ID, Source: changed.Source,
		Type: "dev.afakt.external." + changed.Kind + ".changed",
		Time: changed.Time.UTC().Format(time.RFC3339),
		Data: externalData{
			Kind: changed.Kind, ID: changed.Record, RepositoryID: changed.RepositoryID,
			InstallationID: changed.InstallationID, Version: changed.Version, ChangedAt: "",
		},
	}
	if !changed.ChangedAt.IsZero() {
		message.Data.ChangedAt = changed.ChangedAt.UTC().Format(time.RFC3339)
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
