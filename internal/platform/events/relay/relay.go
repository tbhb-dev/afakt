// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package relay publishes the rows of the outbox to the stream AFAKT_EVENTS.
// Nothing else publishes there. The relay is one Temporal workflow with a fixed
// ID, so there's never a second one, and one activity that runs as long as it.
//
// A server calls [Relay.Prepare] and [Relay.Register] at its start, starts
// its worker, and then calls [Start].
package relay

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/temporalworker"
)

// WorkflowID is the fixed ID of the relay's workflow.
const WorkflowID = "afakt/outbox-relay"

// The stream of change events, as the page on event delivery sets it.
const (
	streamName     = "AFAKT_EVENTS"
	streamSubjects = "afakt.events.>"
	streamAge      = 24 * time.Hour
	streamBytes    = nats.EventsMaxBytes
	// 8 KiB for the event, and the rest for NATS headers.
	streamMessage    = 9 << 10
	streamDuplicates = 2 * time.Minute
)

const (
	// The activity says at least every publishLimit or databaseLimit that it's
	// alive, so it has time to spare. After a killed server, the next one goes on
	// within this.
	heartbeatTimeout = 30 * time.Second
	// The activity ends only when something stops it. A run this long starts anew.
	runTimeout = 24 * time.Hour
	retryPause = time.Second
)

// Outbox is the rows that the relay publishes. [events.Outbox] is the one of the
// database.
type Outbox interface {
	// Pending returns at most limit unpublished rows after the ID after, in ID order.
	Pending(ctx context.Context, after string, limit int) ([]events.Message, error)
	// MarkPublished says that these rows are published.
	MarkPublished(ctx context.Context, identifiers []string) error
	// DeletePublished deletes the rows that were published longer than age ago.
	DeletePublished(ctx context.Context, age time.Duration) error
}

// Relay publishes the rows of an outbox on a bus.
type Relay struct {
	outbox Outbox
	bus    nats.Bus
	log    *slog.Logger
	// page is how many rows the relay reads at once.
	page int
}

// New returns the relay of outbox on bus, which reports to log.
func New(outbox Outbox, bus nats.Bus, log *slog.Logger) Relay {
	const page = 500

	return Relay{outbox: outbox, bus: bus, log: log, page: page}
}

// Prepare tries to set up the stream before the worker starts. A setup failure
// leaves the server available, and the relay tries again once it runs. That
// can't help if the embedded NATS didn't turn on JetStream.
func (r Relay) Prepare(ctx context.Context) {
	limited, cancel := context.WithTimeout(ctx, setUpLimit)
	defer cancel()

	r.report(ctx, false, r.SetUpStream(limited))
}

// SetUpStream creates the stream AFAKT_EVENTS, or gives the one that's there its
// settings. It turns on JetStream of an embedded server first. The relay also
// calls it when a pass failed and NATS doesn't have the stream, so a server
// whose call fails can go on.
func (r Relay) SetUpStream(ctx context.Context) error {
	err := r.bus.EnableStreams()
	if err != nil {
		return fmt.Errorf("set up %s: %w", streamName, err)
	}

	streams, err := r.bus.JetStream()
	if err != nil {
		return fmt.Errorf("set up %s: %w", streamName, err)
	}

	var cfg jetstream.StreamConfig

	cfg.Name, cfg.Subjects = streamName, []string{streamSubjects}
	cfg.MaxAge, cfg.MaxBytes, cfg.MaxMsgSize = streamAge, streamBytes, streamMessage
	// A full stream loses its oldest event, so that it never holds up the relay.
	cfg.Discard, cfg.Duplicates = jetstream.DiscardOld, streamDuplicates

	err = nats.EnsureStream(ctx, streams, cfg)
	if err != nil {
		return fmt.Errorf("set up the stream: %w", err)
	}

	return nil
}

// Register adds the relay's workflow and its activity to registry. The activity
// keeps one of the worker's activity slots for as long as the relay runs.
func (r Relay) Register(registry temporalworker.Registry) {
	registry.RegisterWorkflow(outboxRelayWorkflow)
	registry.RegisterActivity(r.relayOutbox)
}

// Start starts the relay's workflow on queue. A relay that already runs goes on
// as it is, on the queue that it has, and that isn't an error.
func Start(ctx context.Context, temporalClient client.Client, queue string) error {
	var options client.StartWorkflowOptions

	options.ID, options.TaskQueue = WorkflowID, queue
	options.WorkflowIDConflictPolicy = enums.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING

	_, err := temporalClient.ExecuteWorkflow(ctx, options, outboxRelayWorkflow)
	if err != nil {
		return fmt.Errorf("start the outbox relay: %w", err)
	}

	return nil
}

// outboxRelayWorkflow runs the relay's one activity, and again after it fails.
// Retries add nothing to the workflow's history, so it stays short.
func outboxRelayWorkflow(ctx workflow.Context) error {
	var retry temporal.RetryPolicy

	// The pause never grows, and the attempts have no end.
	retry.InitialInterval, retry.BackoffCoefficient = retryPause, 1

	var (
		options workflow.ActivityOptions
		// Only the method's name counts here. The worker runs the relay that it registered.
		registered Relay
	)

	options.StartToCloseTimeout, options.HeartbeatTimeout = runTimeout, heartbeatTimeout
	options.RetryPolicy = &retry

	activity := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, options), registered.relayOutbox,
	)

	err := activity.Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("relay the outbox: %w", err)
	}

	return nil
}
