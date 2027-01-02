// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package nats stores agent session transcripts in JetStream.
package nats

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nats-io/nats.go/jetstream"

	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

// Transcripts holds the two streams shared by all agent sessions.
type Transcripts struct {
	Control, Output TranscriptStream
}

// TranscriptStream holds one kind of event for all sessions.
type TranscriptStream struct {
	client       jetstream.JetStream
	name, prefix string
}

// Open creates the shared transcript streams or updates their settings.
func Open(ctx context.Context, bus busnats.Bus) (Transcripts, error) {
	err := bus.EnableStreams()
	if err != nil {
		return Transcripts{}, fmt.Errorf("enable JetStream for session transcripts: %w", err)
	}

	client, err := bus.JetStream()
	if err != nil {
		return Transcripts{}, err
	}

	streams := Transcripts{
		Control: TranscriptStream{
			client: client,
			name:   "AFAKT_SESSION_CONTROL",
			prefix: "afakt.sessions.control.",
		},
		Output: TranscriptStream{
			client: client,
			name:   "AFAKT_SESSION_OUTPUT",
			prefix: "afakt.sessions.output.",
		},
	}

	err = errors.Join(
		streams.Control.ensure(ctx, busnats.SessionControlMaxBytes),
		streams.Output.ensure(ctx, busnats.SessionOutputMaxBytes),
	)

	return streams, err
}

// Append stores an event if previous is still the last sequence of this session's
// subject. Use zero for its first event. It returns the new stream sequence.
func (s TranscriptStream) Append(
	ctx context.Context,
	session string,
	previous uint64,
	payload []byte,
) (uint64, error) {
	subject, err := s.subject(session)
	if err != nil {
		return 0, err
	}

	ack, err := s.client.Publish(ctx, subject, payload, jetstream.WithExpectStream(s.name),
		jetstream.WithExpectLastSequencePerSubject(previous), jetstream.WithRetryAttempts(0))
	if err != nil {
		return 0, fmt.Errorf("append to %s: %w", s.name, err)
	}

	return ack.Sequence, nil
}

// Purge removes just this session's events from the stream.
func (s TranscriptStream) Purge(ctx context.Context, session string) error {
	subject, err := s.subject(session)
	if err != nil {
		return err
	}

	stream, err := s.client.Stream(ctx, s.name)
	if err != nil {
		return fmt.Errorf("read %s: %w", s.name, err)
	}

	err = stream.Purge(ctx, jetstream.WithPurgeSubject(subject))
	if err != nil {
		return fmt.Errorf("purge subject in %s: %w", s.name, err)
	}

	return nil
}

func (s TranscriptStream) ensure(ctx context.Context, maxBytes int64) error {
	var cfg jetstream.StreamConfig

	cfg.Name, cfg.Subjects = s.name, []string{s.prefix + "*"}
	cfg.MaxBytes, cfg.Storage = maxBytes, jetstream.FileStorage
	cfg.Retention, cfg.Discard = jetstream.LimitsPolicy, jetstream.DiscardNew
	cfg.DenyDelete = true

	return busnats.EnsureStream(ctx, s.client, cfg)
}

var errSessionID = errors.New("session ID must be a single literal NATS subject token")

func (s TranscriptStream) subject(session string) (string, error) {
	if session == "" || strings.IndexFunc(session, func(r rune) bool {
		return r <= ' ' || r == 127 || r == '.' || r == '*' || r == '>'
	}) >= 0 {
		return "", errSessionID
	}

	return s.prefix + session, nil
}
