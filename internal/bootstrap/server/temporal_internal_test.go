// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/workflow"
)

func TestHelloWorkflow(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	var addresses config.Addresses

	srv, err := startTemporal(ctx, addresses)
	requireOK(t, err)

	defer srv.stop()

	var opts client.StartWorkflowOptions

	opts.TaskQueue = helloQueue

	temporalClient := srv.conn
	if temporalClient == nil {
		t.Error("Temporal returned a nil client")

		return
	}

	run, err := temporalClient.ExecuteWorkflow(ctx, opts, workflow.HelloWorkflow, "Ada")
	if err != nil {
		t.Fatal(err)
	}

	if run == nil {
		t.Error("Temporal returned a nil workflow run")

		return
	}

	var got string

	err = run.Get(ctx, &got)
	if err != nil {
		t.Fatal(err)
	}

	if got != "Hello, Ada!" {
		t.Fatalf("unexpected greeting %q", got)
	}
}
