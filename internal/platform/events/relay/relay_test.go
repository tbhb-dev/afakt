// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package relay_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/events/relay"
	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const queue = "relay-test"

// temporal is an embedded Temporal for one test.
func temporal(t *testing.T) *temporalserver.Server {
	t.Helper()

	started, err := temporalserver.Start(t.Context(), "test", "", slog.New(slog.DiscardHandler))
	if err != nil || started == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(func() {
		err := started.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	return started
}

// work runs a worker with the relay, until the function that it returns.
func work(t *testing.T, service *temporalserver.Server, publisher relay.Relay) func() {
	t.Helper()

	var options worker.Options

	polling := worker.New(service.Client, queue, options)
	publisher.Register(polling)
	must(t, polling.Start())

	return polling.Stop
}

// run describes the relay's workflow. It returns the run's ID, its status, and
// when the activity last said that it's alive.
func run(
	t *testing.T, service *temporalserver.Server,
) (string, enums.WorkflowExecutionStatus, time.Time) {
	t.Helper()

	described, err := service.Client.DescribeWorkflowExecution(
		t.Context(),
		"afakt/outbox-relay",
		"",
	)
	must(t, err)

	var beat time.Time

	for _, activity := range described.GetPendingActivities() {
		if activity.GetLastHeartbeatTime() != nil {
			beat = activity.GetLastHeartbeatTime().AsTime()
		}
	}

	info := described.GetWorkflowExecutionInfo()

	return info.GetExecution().GetRunId(), info.GetStatus(), beat
}

// relayed is a running relay with its database, NATS, and Temporal.
type relayed struct {
	env       module
	outbox    events.Outbox
	bus       nats.Bus
	service   *temporalserver.Server
	publisher relay.Relay
}

// sent waits until no row waits to be published.
func (r relayed) sent(t *testing.T, what string) {
	t.Helper()

	eventually(t, what, func() bool { return len(pending(t, r.outbox)) == 0 })
}

// A change's event reaches the stream through the running workflow, also after
// its worker was away, and a second start is no error.
func TestRelay(t *testing.T) {
	t.Parallel()

	for name, open := range databases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var running relayed

			running.env = module{open(t).For("events")}
			running.outbox = events.NewOutbox(running.env.handle)
			running.bus, running.service = embedded(t), temporal(t)
			running.publisher = setUp(t, running.outbox, running.bus)

			stop := work(t, running.service, running.publisher)

			running.firstEvent(t)
			running.secondStart(t)
			running.afterRestart(t, stop)
		})
	}
}

// firstEvent starts the relay, and reads the event of a change from the stream.
func (r relayed) firstEvent(t *testing.T) {
	t.Helper()

	r.env.record(t, 1)
	first := oldest(t, r.outbox)

	must(t, relay.Start(t.Context(), r.service.Client, queue))
	r.sent(t, "the first event is in the stream")

	var want, got map[string]any

	must(t, json.Unmarshal(first.Document, &want))
	must(t, json.Unmarshal(published(t, r.bus)[first.ID], &got))

	if got["id"] != first.ID || got["type"] != want["type"] ||
		got["type"] != "dev.afakt.project.changed" {
		t.Errorf("the stream has %v, want %v", got, want)
	}
}

// secondStart leaves the run of the running relay as it is.
func (r relayed) secondStart(t *testing.T) {
	t.Helper()

	runID, _, _ := run(t, r.service)

	must(t, relay.Start(t.Context(), r.service.Client, queue))

	again, status, _ := run(t, r.service)
	if again != runID || status != enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
		t.Errorf("after a second start, run %s is %s, want %s still running", again, status, runID)
	}

	eventually(t, "the activity says that it's alive", func() bool {
		_, _, beat := run(t, r.service)

		return !beat.IsZero()
	})

	// The relay is running, so this change takes about a second.
	began := time.Now()

	r.env.record(t, 1)
	r.sent(t, "the second event is in the stream")
	t.Logf("the second event took %s", time.Since(began))
}

// afterRestart stops the worker, and expects a new one to go on.
func (r relayed) afterRestart(t *testing.T, stop func()) {
	t.Helper()

	stop()
	r.env.record(t, 1)

	defer work(t, r.service, r.publisher)()

	must(t, relay.Start(t.Context(), r.service.Client, queue))
	r.sent(t, "the event of a change while the worker was away")

	if got := len(published(t, r.bus)); got != 3 {
		t.Errorf("the stream has %d events, want 3", got)
	}
}

// While NATS is away, rows wait. The relay goes on trying, and sets up the
// stream again in a NATS that has lost it.
func TestNATSAway(t *testing.T) {
	t.Parallel()

	env := module{sqlitetest.Open(t).For("events")}
	outbox := events.NewOutbox(env.handle)
	first := listen(t, -1, t.TempDir())
	bus := first.connect(t)
	service := temporal(t)

	var log lines

	publisher := relay.New(outbox, bus, slog.New(slog.NewTextHandler(&log, nil)))
	must(t, publisher.SetUpStream(t.Context()))

	defer work(t, service, publisher)()

	must(t, relay.Start(t.Context(), service.Client, queue))
	env.record(t, 1)
	eventually(t, "an event while NATS is up", func() bool { return len(pending(t, outbox)) == 0 })

	first.stop()
	env.record(t, 2)
	eventually(
		t,
		"the relay reports that it fails",
		func() bool { return log.count("failed, and tries again") == 1 },
	)

	if got := len(pending(t, outbox)); got != 2 {
		t.Fatalf("%d rows wait while NATS is away, want 2", got)
	}

	// The new server has the old one's port and none of its streams.
	listen(t, first.port, t.TempDir())
	eventually(
		t,
		"the waiting events once NATS is back",
		func() bool { return len(pending(t, outbox)) == 0 },
	)
	eventually(
		t,
		"the relay reports that it works",
		func() bool { return log.count("works again") == 1 },
	)

	if got := len(published(t, bus)); got != 2 {
		t.Errorf("the new stream has %d events, want 2", got)
	}

	_, status, _ := run(t, service)
	if status != enums.WORKFLOW_EXECUTION_STATUS_RUNNING ||
		log.count("failed, and tries again") != 1 {
		t.Errorf(
			"the workflow is %s after %d reports",
			status,
			log.count("failed, and tries again"),
		)
	}
}

// A start reports a Temporal that doesn't take it.
func TestStartFails(t *testing.T) {
	t.Parallel()

	var options client.Options

	// Nothing listens on port 1.
	options.HostPort = "127.0.0.1:1"

	lazy, err := client.NewLazyClient(options)
	if err != nil || lazy == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(lazy.Close)

	stopped, stop := context.WithCancel(t.Context())
	stop()

	err = relay.Start(stopped, lazy, queue)
	if err == nil || !strings.HasPrefix(err.Error(), "start the outbox relay: ") {
		t.Errorf("got %v, want a failed start", err)
	}
}
