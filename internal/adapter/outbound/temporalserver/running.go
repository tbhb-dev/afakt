// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"fmt"
	"log/slog"
	"os"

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
// otherwise. The embedded one names its workers by version. It keeps its history in
// folder, or in memory without one, and reports to log.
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

		run.conn = embedded.GetDefaultClient()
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

// AgentStarter starts and reads agent launches on this Temporal.
func (r Running) AgentStarter() AgentStarter { return AgentStarter{Client: r.conn} }

// Stop closes the client, and the embedded Temporal with it.
func (r Running) Stop() { r.stop() }

// Healthy says whether Temporal answers its health check.
func (r Running) Healthy(ctx context.Context) bool {
	_, err := r.conn.CheckHealth(ctx, nil)

	return err == nil
}
