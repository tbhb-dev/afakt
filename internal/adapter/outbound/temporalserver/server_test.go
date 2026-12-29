// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"context"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
)

// Temporal's own worker starts before any of ours. If it reports our name, the
// library didn't hash the program to make one.
func TestStartNamesBuild(t *testing.T) {
	t.Parallel()

	const version = "v1.2.3"

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	server := temporalserver.StartInMemory(t, version)

	var opts client.Options

	opts.HostPort, opts.Namespace = server.GetFrontendHostPort(), "temporal-system"

	conn, err := client.DialContext(ctx, opts)
	if err != nil || conn == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	defer conn.Close()

	for {
		// The worker shows up here with its first request for work.
		queue, err := conn.DescribeTaskQueue(
			ctx, "default-worker-tq", enums.TASK_QUEUE_TYPE_WORKFLOW,
		)
		if err != nil {
			t.Fatal(err)
		}

		if pollers := queue.GetPollers(); len(pollers) > 0 {
			//nolint:staticcheck // The field that replaces it is empty without a deployment.
			build := pollers[0].GetWorkerVersionCapabilities().GetBuildId()
			if build != version {
				t.Fatalf("Temporal's worker has the build %q, want %q", build, version)
			}

			return
		}
	}
}
