// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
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
		registry.RegisterActivity(activities.Hello)
	})

	return srv
}
