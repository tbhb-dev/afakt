// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package localworkload puts together what runs workloads on this computer, without a
// server.
package localworkload

import (
	"context"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/driver/diskspace"
	"go.tbhb.dev/afakt/internal/driver/folders"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
	signals "go.tbhb.dev/afakt/internal/driver/signals/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// New returns the service for local workloads and its host, which a worker asks for its
// slot. lookup finds the settings in the environment, and each call uses the current
// ones. Without telemetry, nobody records the calls of an image fetch.
func New(
	lookup func(string) (string, bool), telemetry *faults.Telemetry,
) (app.Service, local.Host) {
	host := local.Host{
		Folders: func(ctx context.Context) (folders.Folders, error) {
			return config.LocalFolders(ctx, lookup)
		},
		Progress: terminaltool.Progress, Free: diskspace.Free, Telemetry: telemetry,
	}

	return app.Service{
		Host:        host,
		ModelSocket: llmlink.Probe{Validate: config.CheckModelSocket},
		Signals:     signals.New(),
		Terminal:    terminaltool.Terminal{},
		Repository:  gitbundle.Repository{},
		Unavailable: programs.Driver{}.CheckWorkloads(),
	}, host
}
