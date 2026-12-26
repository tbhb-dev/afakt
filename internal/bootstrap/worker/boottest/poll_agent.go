// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package boottest provides worker integration fixtures.
package boottest

import (
	"context"
	"os"
	"testing"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// PollAgent starts a named SDK worker with the production workflow and an injected runner.
func PollAgent(t *testing.T, conn client.Client, name string, run app.RunMain) {
	t.Helper()

	var opts worker.Options

	registry := worker.New(conn, workflow.WorkerQueue(name), opts)
	registry.RegisterWorkflow(workflow.AgentLauncher)

	var harness activities.AgentHarness

	harness.Worker, harness.Run = name, (app.Agent{Run: run}).Launch
	harness.View = func(context.Context, string) (workload.LocalView, error) {
		return workload.LocalView{}, os.ErrNotExist
	}
	registry.RegisterActivity(&harness)

	err := registry.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(registry.Stop)
}
