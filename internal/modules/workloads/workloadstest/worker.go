// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadstest

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworker"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// Settings are what one start of a worker's program gets.
type Settings struct {
	// Dir is the worker's data folder, which is made if it isn't there. Its path has
	// to be short enough for a socket in it.
	Dir string
	// Version is the version of afakt, which a ready worker shares with its server.
	Version  string
	Machines *Machines
	// Now is the clock of joins and certificates.
	Now func() time.Time
	Log *slog.Logger
	// NoHypervisor starts the worker without a ready hypervisor, so it joins and
	// reports without taking workloads.
	//exhaustruct:optional
	NoHypervisor bool
	// ReportInterval is the shortest time from one report to the next. Zero means
	// what a worker's program has.
	//exhaustruct:optional
	ReportInterval time.Duration
}

// Worker is one start of a worker's program: its module, running.
type Worker struct {
	*afaktworker.Module

	// Stop ends the program, and waits for it. Calling it again does nothing.
	Stop func()
}

// noStore is a system without a store of secrets, so that no test can reach the
// keychain of its computer.
type noStore struct{}

func (noStore) Write(context.Context, string, []byte) error { return secrets.ErrNoSecretStore }

func (noStore) Read(context.Context, string) ([]byte, error) {
	return nil, secrets.ErrNoSecretStore
}

func (noStore) Delete(context.Context, string) error { return secrets.ErrNoSecretStore }

// vz stands in for a hypervisor that runs the machines.
type vz struct{}

func (vz) Name() string           { return "vz" }
func (vz) RunsWorkloads() bool    { return true }
func (vz) IsolationLevel() string { return "" }

// noHypervisor stands in for a host whose hypervisor is unavailable.
type noHypervisor struct{}

func (noHypervisor) Name() string           { return "" }
func (noHypervisor) RunsWorkloads() bool    { return false }
func (noHypervisor) IsolationLevel() string { return "" }

// plenty is the memory of the computer that a test's worker says it has.
const plenty = 64 << 30

// roomy is a computer with room for any test's workload.
type roomy struct{}

func (roomy) TotalMemory() (uint64, error) { return plenty, nil }

// Start starts a worker as its program wires it, with a key file in place of the
// system's store of secrets, and the test's machines in place of virtual ones. The
// test's end stops it.
func Start(t *testing.T, settings Settings) *Worker {
	t.Helper()

	err := folders.PrepareDirectory(settings.Dir)
	if err != nil {
		t.Fatal(err)
	}

	deps := afaktworker.HostDeps(t.Context(), afaktworker.HostConfig{
		Version: settings.Version, DataDir: settings.Dir, VMImage: "",
		KeyInFile: true, Now: settings.Now,
	}, noStore{}, settings.Log)
	deps.Folders, deps.Computer, deps.Hypervisor = settings.Machines, roomy{}, vz{}
	deps.ReportInterval = settings.ReportInterval

	if settings.NoHypervisor {
		deps.Hypervisor = noHypervisor{}
	}

	deps.Reserve = workloads.WorkerResources{CPUs: 0, MemoryBytes: 0, Workloads: 0}

	module := afaktworker.New(deps)
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{})

	go func() {
		defer close(done)

		_ = module.Run(ctx) // It returns nil.
	}()

	worker := &Worker{Module: module, Stop: func() {
		cancel()
		<-done
	}}
	t.Cleanup(worker.Stop)

	return worker
}
