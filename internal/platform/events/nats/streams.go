// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// ClusterCopies is how many copies a new stream or bucket asks for.
const ClusterCopies = 3

// NATS's own text: "replicas > 1 not supported in non-clustered mode".
const replicasNotSupported jetstream.ErrorCode = 10074

// File limits of the streams and buckets that share the embedded JetStream budget.
const (
	EventsMaxBytes               = 256 << 20
	ExternalEventsMaxBytes       = 64 << 20
	ContentMaxBytes              = 512 << 20
	SessionControlMaxBytes       = 256 << 20
	SessionOutputMaxBytes        = 1 << 40
	DefaultLogsTotal       int64 = 1 << 40

	// Leave room for events, content, and session control beside the output stream.
	nonLogStoreBytes = SessionOutputMaxBytes + 2<<30
	embeddedMemory   = 32 << 20
)

var _ error = (*jetstream.APIError)(nil) // errortype: NATS returns it as a pointer.

var errStreamRequest = errors.New("NATS request failed")

// EnableStreams turns on JetStream of the embedded server, which keeps its data in
// the folder of Start and syncs every write. It does nothing for a connection to
// another server. A later call changes nothing and returns what the first one did.
func (b Bus) EnableStreams() error {
	if b.streams == nil {
		return nil
	}

	return b.streams()
}

// Client is the NATS library's client for the streams and buckets on a bus.
type Client struct {
	jetstream.JetStream
}

// JetStream returns a client for the streams and buckets on this bus.
func (b Bus) JetStream() (Client, error) {
	client, err := jetstream.New(b.conn)
	if err != nil {
		return Client{}, StreamError("use JetStream", err)
	}

	return Client{JetStream: client}, nil
}

// EnsureStream creates the stream of cfg, or updates it to cfg. It ignores
// cfg.Replicas: a stream that exists keeps its number of copies, and a new one gets
// ClusterCopies, or one from a single server.
func EnsureStream(
	ctx context.Context, client jetstream.JetStream, cfg jetstream.StreamConfig,
) error {
	existing, err := client.Stream(ctx, cfg.Name)
	if errors.Is(err, jetstream.ErrStreamNotFound) {
		return createStream(ctx, client, cfg)
	}

	if err != nil {
		return StreamError("read "+cfg.Name, err)
	}

	// Never ask for more copies of an existing stream. A single server of version 2.11.8
	// accepts that, and loses the stream at its next restart (tried on 2026-12-28).
	cfg.Replicas = existing.CachedInfo().Config.Replicas

	_, err = client.UpdateStream(ctx, cfg)
	if err != nil {
		return StreamError("update "+cfg.Name, err)
	}

	return nil
}

// SingleServer says whether NATS refused more than one copy because it isn't a cluster.
func SingleServer(err error) bool {
	refused, ok := errors.AsType[*jetstream.APIError](err)

	return ok && refused.ErrorCode == replicasNotSupported
}

// StreamError says that action failed with err. It keeps addresses and descriptions
// from a remote server out of the text, so that both stay out of logs.
func StreamError(action string, err error) error {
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

// enableJetStream isn't part of the options of the start: NATS would only log a
// fault in the folder.
func enableJetStream(srv *server.Server, folder string, logsTotal int64) error {
	var cfg server.JetStreamConfig

	cfg.StoreDir, cfg.MaxStore, cfg.MaxMemory = folder, nonLogStoreBytes+logsTotal, embeddedMemory
	cfg.SyncAlways = true

	err := srv.EnableJetStream(&cfg)
	if err != nil {
		return fmt.Errorf("turn on JetStream in %s: %w", folder, err)
	}

	return nil
}

// createStream asks for the copies that a cluster keeps, and takes one from a single server.
func createStream(
	ctx context.Context, client jetstream.JetStream, cfg jetstream.StreamConfig,
) error {
	cfg.Replicas = ClusterCopies

	_, err := client.CreateStream(ctx, cfg)

	if SingleServer(err) {
		cfg.Replicas = 1
		_, err = client.CreateStream(ctx, cfg)
	}

	if err != nil {
		return StreamError("create "+cfg.Name, err)
	}

	return nil
}
