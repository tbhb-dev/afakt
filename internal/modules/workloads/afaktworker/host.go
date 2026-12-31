// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker

import (
	"context"
	"log/slog"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workeridentity"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/diskspace"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/memory"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// HostConfig is the configuration of the named worker on this host. The caller
// holds the data folder's lock for the lifetime of the module.
type HostConfig struct {
	Name, Version     string
	DataDir, LinkPath string
	// VMImage is the path of a local VM image archive to boot in place of the
	// pinned registry image. Empty fetches the pinned image.
	//exhaustruct:optional
	VMImage string
}

// Connect wires the named worker to its implementation of the host and server ports.
func Connect(
	ctx context.Context,
	cfg HostConfig,
	wire *worker.ClientWithResponses,
	log *slog.Logger,
) *Module {
	var paths folders.Folders

	paths.Assets = cfg.DataDir
	paths.State = filepath.Join(cfg.DataDir, "workloads")
	paths.Cache = filepath.Join(cfg.DataDir, "cache")
	paths.Logs = filepath.Join(cfg.DataDir, "logs")
	paths.Runtime, paths.Link = filepath.Join(cfg.DataDir, "run"), cfg.LinkPath

	reserve := workloads.DefaultConfig()

	return New(Deps{
		Name:     cfg.Name,
		Version:  cfg.Version,
		Platform: programs.New().Platform(),
		Reserve: workloads.WorkerResources{
			CPUs:        reserve.ReservedCPUs,
			MemoryBytes: reserve.ReservedBytes,
			Workloads:   0,
		},
		Log: log,
		Open: func(ctx context.Context) (*app.Identity, error) {
			return workeridentity.Open(ctx, cfg.DataDir)
		},
		Computer:   computer{},
		Hypervisor: checkHypervisor(ctx),
		Faults:     workerFaults{},
		Folders: local.Server{
			Folders: func(context.Context) (folders.Folders, error) { return paths, nil },
			Free:    diskspace.Free,
			VMImage: cfg.VMImage,
		},
		Server: workerapi.New(wire),
	})
}

type computer struct{}

func (computer) TotalMemory() (uint64, error) { return memory.Total() }

type hypervisor struct {
	name  string
	level string
	ready bool
}

func checkHypervisor(ctx context.Context) hypervisor {
	binary, err := local.SupervisorBinary()
	driver := host.New(binary, "")

	if err == nil {
		err = driver.CheckHost(ctx)
	}

	name := driver.Name()
	if name == "none" {
		name = ""
	}

	return hypervisor{name: name, level: host.IsolationLevel(), ready: host.TakesLaunches(err)}
}

func (h hypervisor) Name() string           { return h.name }
func (h hypervisor) RunsWorkloads() bool    { return h.ready }
func (h hypervisor) IsolationLevel() string { return h.level }

type workerFaults struct{}

func (workerFaults) WorkerIdentity(
	ctx context.Context,
	log *slog.Logger,
	report app.IdentityFault,
) {
	faults.ReportWorkerIdentity(
		ctx,
		log,
		report.Resolved,
		report.Since,
		report.Tries,
		report.LastError,
	)
}
