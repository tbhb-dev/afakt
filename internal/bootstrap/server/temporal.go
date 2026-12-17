// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"log/slog"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

const helloQueue = "hello"

func startTemporal() *temporalserver.Server {
	srv := temporalserver.Start()
	srv.NewWorker(helloQueue, func(registry worker.Registry) {
		registry.RegisterWorkflow(workflow.HelloWorkflow)
		registry.RegisterWorkflow(workflow.EchoWorkflow)
		registry.RegisterActivity(activities.Hello)
	})

	return srv
}

func runEcho(ctx context.Context, log *slog.Logger, srv *temporalserver.Server) {
	var opts client.StartWorkflowOptions

	opts.TaskQueue = helloQueue

	conn := srv.GetDefaultClient()
	if conn == nil {
		log.ErrorContext(ctx, "Temporal returned a nil client")

		return
	}

	run, err := conn.ExecuteWorkflow(ctx, opts, workflow.EchoWorkflow, "hello")
	if err != nil || run == nil {
		if ctx.Err() == nil {
			log.ErrorContext(ctx, "start echo", "error", err)
		}

		return
	}

	var result string

	err = run.Get(ctx, &result)
	if err != nil {
		if ctx.Err() == nil {
			log.ErrorContext(ctx, "wait for echo", "error", err)
		}

		return
	}

	log.InfoContext(ctx, "echo completed", "result", result)
}
