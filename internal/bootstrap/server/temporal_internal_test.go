// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/workflow"
)

func TestHelloWorkflow(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	srv := startTemporal()
	defer srv.Stop()

	var opts client.StartWorkflowOptions

	opts.TaskQueue = helloQueue

	run, err := srv.GetDefaultClient().ExecuteWorkflow(ctx, opts, workflow.HelloWorkflow, "Ada")
	if err != nil {
		t.Fatal(err)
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
