// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
)

const tracesExporter = "OTEL_TRACES_EXPORTER"

// Running is the Temporal that a server uses, embedded or at an address.
type Running struct {
	conn               client.Client
	address, namespace string
	stop               func()
}

// Open starts the embedded Temporal without an address, and dials the one at address
// otherwise. The embedded one names its workers by version, keeps its history in folder,
// or in memory without one, and reports to log.
func Open(
	ctx context.Context, address, namespace, version, folder string, log *slog.Logger,
) (Running, error) {
	var run Running

	if address == "" {
		// The embedded Temporal reads this itself and refuses an empty value, which
		// OpenTelemetry treats as unset. Without the variable, it exports no traces.
		if exporter, ok := os.LookupEnv(tracesExporter); ok && exporter == "" {
			err := os.Unsetenv(tracesExporter)
			if err != nil {
				return run, fmt.Errorf("unset %s: %w", tracesExporter, err)
			}
		}

		embedded, err := Start(ctx, version, folder, log)
		if err != nil {
			return run, fmt.Errorf("start Temporal: %w", err)
		}

		run.conn = embedded.Client
		run.address, run.namespace = embedded.GetFrontendHostPort(), embedded.GetDefaultNamespace()
		run.stop = embedded.Stop

		return run, nil
	}

	var opts client.Options

	opts.HostPort, opts.Namespace = address, namespace

	conn, err := client.DialContext(ctx, opts)
	if err != nil {
		return run, fmt.Errorf("dial Temporal: %w", err)
	}

	run.conn, run.stop = conn, conn.Close
	run.address, run.namespace = opts.HostPort, opts.Namespace

	return run, nil
}

// Address is where Temporal's frontend listens.
func (r Running) Address() string { return r.address }

// Namespace is the one that the server's workflows run in.
func (r Running) Namespace() string { return r.namespace }

// Client is the SDK's client for this Temporal. Stop closes it.
//
//nolint:ireturn // The SDK gives its client only as an interface.
func (r Running) Client() client.Client { return r.conn }

// Stop closes the client, and the embedded Temporal with it.
func (r Running) Stop() { r.stop() }

// LastPoll returns when the poller with this identity last asked queue for a
// task, or zero if Temporal knows of no such poller. Any other poller of the
// queue doesn't count.
func (r Running) LastPoll(ctx context.Context, queue, identity string) (time.Time, error) {
	var last time.Time

	for _, kind := range []enums.TaskQueueType{
		enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY,
	} {
		described, err := r.conn.DescribeTaskQueue(ctx, queue, kind)
		if err != nil {
			return time.Time{}, fmt.Errorf("describe the task queue: %w", err)
		}

		for _, poller := range described.GetPollers() {
			polled := poller.GetLastAccessTime().AsTime()
			if poller.GetIdentity() == identity && polled.After(last) {
				last = polled
			}
		}
	}

	return last, nil
}

// Healthy says whether Temporal answers its health check.
func (r Running) Healthy(ctx context.Context) bool {
	_, err := r.conn.CheckHealth(ctx, nil)

	return err == nil
}
