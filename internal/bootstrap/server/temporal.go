// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"log/slog"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

const helloQueue = "hello"

type temporalService struct {
	conn               client.Client
	address, namespace string
	stop               func()
}

func startTemporal(ctx context.Context, cfg config.Addresses) (temporalService, error) {
	var srv temporalService

	if cfg.TemporalAddress == "" {
		embedded := temporalserver.Start()
		srv.conn = embedded.GetDefaultClient()
		srv.address, srv.namespace = embedded.GetFrontendHostPort(), embedded.GetDefaultNamespace()
		srv.stop = embedded.Stop
	} else {
		var opts client.Options

		opts.HostPort, opts.Namespace = cfg.TemporalAddress, cfg.TemporalNamespace

		conn, err := client.DialContext(ctx, opts)
		if err != nil {
			return srv, fmt.Errorf("dial Temporal: %w", err)
		}

		srv.conn, srv.stop = conn, conn.Close
		srv.address, srv.namespace = opts.HostPort, opts.Namespace
	}

	var options worker.Options

	hello := worker.New(srv.conn, helloQueue, options)
	hello.RegisterWorkflow(workflow.HelloWorkflow)
	hello.RegisterWorkflow(workflow.EchoWorkflow)
	hello.RegisterActivity(activities.Hello)

	err := hello.Start()
	if err != nil {
		srv.stop()

		return temporalService{}, fmt.Errorf("start hello worker: %w", err)
	}

	closeService := srv.stop
	srv.stop = func() { hello.Stop(); closeService() }

	return srv, nil
}

func runEcho(ctx context.Context, log *slog.Logger, conn client.Client) {
	var opts client.StartWorkflowOptions

	opts.TaskQueue = helloQueue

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
