// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workeridentity"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/diskspace"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/memory"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

// HostConfig is the configuration of the worker on this host. The caller holds the
// data folder's lock for the lifetime of the module.
type HostConfig struct {
	Version, DataDir string
	// LinkPath is the server's link.sock, which supervisors and proxies use until
	// they have tokens. Without it, the worker joins and reports, and runs no
	// workload.
	//exhaustruct:optional
	LinkPath string
	// VMImage is the path of a local VM image archive to boot in place of the
	// pinned registry image. Empty fetches the pinned image.
	//exhaustruct:optional
	VMImage string
	// KeyInFile keeps the worker's lasting key as a file in the data folder, also on
	// a system whose keys are in its store.
	//exhaustruct:optional
	KeyInFile bool
	// Now is the clock of joins and certificates. Nil means the computer's.
	//exhaustruct:optional
	Now func() time.Time
}

// Store is the system's store of secrets, for the worker's lasting key.
type Store = workerkey.Store

// Connect wires the worker to its implementation of the host and server ports.
func Connect(ctx context.Context, cfg HostConfig, store Store, log *slog.Logger) *Module {
	return New(HostDeps(ctx, cfg, store, log))
}

// HostDeps are the adapters of [Connect]. A test of this module replaces the ones of
// the virtual machines.
func HostDeps(ctx context.Context, cfg HostConfig, store Store, log *slog.Logger) Deps {
	var paths folders.Folders

	paths.Assets = cfg.DataDir
	paths.State = filepath.Join(cfg.DataDir, "workloads")
	paths.Cache = filepath.Join(cfg.DataDir, "cache")
	paths.Logs = filepath.Join(cfg.DataDir, "logs")
	paths.Runtime, paths.Link = filepath.Join(cfg.DataDir, "run"), cfg.LinkPath

	reserve := workloads.DefaultConfig()

	return Deps{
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
		Hypervisor: checkHypervisor(ctx, cfg.LinkPath != ""),
		Faults:     workerFaults{},
		Folders: local.Server{
			Folders: func(context.Context) (folders.Folders, error) { return paths, nil },
			Free:    diskspace.Free,
			VMImage: cfg.VMImage,
		},
		Member: membership(cfg, store),
		Dial: func(session *app.Session) (app.WorkerServer, error) {
			client, err := workerapi.SessionClient(session)
			if err != nil {
				return nil, fmt.Errorf("connect workloads to the server: %w", err)
			}

			return workerapi.New(client, session.TrustDomain()), nil
		},
	}
}

// membership is what the worker with this folder joins its server with.
func membership(cfg HostConfig, store Store) app.Membership {
	folder := workerrecord.Folder{Path: cfg.DataDir, Writer: atomicfile.Writer{Fail: nil}}

	key := workerkey.New(folder, store)
	if cfg.KeyInFile {
		key = key.InWorkerFolder()
	}

	member := workerapi.Membership(folder, key)
	if cfg.Now != nil {
		member.Now = cfg.Now
	}

	return member
}

type computer struct{}

func (computer) TotalMemory() (uint64, error) { return memory.Total() }

type hypervisor struct {
	name  string
	level string
	ready bool
}

// checkHypervisor says what runs virtual machines here. Without the server's
// link.sock, which a supervisor needs, the worker runs none.
func checkHypervisor(ctx context.Context, linked bool) hypervisor {
	binary, err := local.SupervisorBinary()
	driver := host.New(binary, "")

	if err == nil {
		err = driver.CheckHost(ctx)
	}

	name := driver.Name()
	if name == "none" {
		name = ""
	}

	return hypervisor{name: name, level: host.IsolationLevel(), ready: err == nil && linked}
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
