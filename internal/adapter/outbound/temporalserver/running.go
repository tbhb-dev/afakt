// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"fmt"
	"os"
	"strings"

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
// otherwise. The embedded one names its workers by version.
func Open(ctx context.Context, address, namespace, version string) (Running, error) {
	var run Running

	if address == "" {
		// The embedded Temporal reads this itself and panics on an empty value, which
		// OpenTelemetry treats as unset. Without the variable, it exports no traces.
		if exporter, ok := os.LookupEnv(tracesExporter); ok && exporter == "" {
			err := os.Unsetenv(tracesExporter)
			if err != nil {
				return run, fmt.Errorf("unset %s: %w", tracesExporter, err)
			}
		}

		embedded := Start(version)
		run.conn = embedded.GetDefaultClient()
		run.address, run.namespace = embedded.GetFrontendHostPort(), embedded.GetDefaultNamespace()
		// embedded.Stop waits a second or more for open requests. That's only worth it
		// with tracing on, because the stop also exports spans that Temporal still
		// holds. Everything else is in memory and ends with the process. Once Temporal keeps
		// its data on disk, this has to be embedded.Stop in both cases.
		run.stop = run.conn.Close
		// Temporal reads this too, and accepts only "otlp" and "none".
		if strings.Contains(os.Getenv(tracesExporter), "otlp") {
			run.stop = embedded.Stop
		}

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

// Stop ends Temporal as Open's comment says.
func (r Running) Stop() { r.stop() }

// Healthy says whether Temporal answers its health check.
func (r Running) Healthy(ctx context.Context) bool {
	_, err := r.conn.CheckHealth(ctx, nil)

	return err == nil
}
