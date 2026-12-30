// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package localworkload puts together what runs workloads on this computer, without a
// server.
package localworkload

import (
	"context"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/hostresources"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/driver/folders"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/driver/signals"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// Server returns what has the folders of the workloads from the server, which a
// named worker reads. lookup finds the settings in the environment.
func Server(lookup func(string) (string, bool)) local.Server {
	return local.Server{Folders: func(ctx context.Context) (folders.Folders, error) {
		return config.ManagedFolders(ctx, lookup)
	}, Free: hostresources.Host{}.Free}
}

// New returns the service for local workloads and its host, which a worker asks for its
// slot's locks. lookup finds the settings in the environment, and each call uses the current
// ones. Without telemetry, nobody records the calls of an image fetch. pull has the server
// download afakt's private image. It's nil for a worker, which takes that image from its cache.
func New(
	lookup func(string) (string, bool), telemetry *faults.Telemetry,
	pull func(ctx context.Context, reference string) (digest string, err error),
) (app.Service, local.Host) {
	host := local.Host{
		Folders: func(ctx context.Context) (folders.Folders, error) {
			return config.LocalFolders(ctx, lookup)
		},
		Managed: func(ctx context.Context) (folders.Folders, error) {
			return config.ManagedFolders(ctx, lookup)
		},
		Progress: terminaltool.Progress, Telemetry: telemetry, PullImage: pull,
	}

	return app.Service{
		Host:        host,
		ModelSocket: llmlink.Probe{Validate: config.CheckModelSocket},
		DiskSpace:   hostresources.Host{},
		Signals:     signals.Driver{},
		Terminal:    terminaltool.Terminal{},
		Repository:  gitbundle.Repository{},
		Unavailable: programs.Driver{}.CheckWorkloads(),
	}, host
}
