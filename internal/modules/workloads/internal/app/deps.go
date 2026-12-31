// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Deps is what the use cases call. A program sets what its use cases need.
type Deps struct {
	// The server.
	//exhaustruct:optional
	Store Store
	//exhaustruct:optional
	Content ContentStore
	//exhaustruct:optional
	Git Git
	//exhaustruct:optional
	Secrets Secrets
	//exhaustruct:optional
	CredentialTokens CredentialTokens
	//exhaustruct:optional
	Images Images
	// Notify ends the wait of a worker's open report for a new instruction.
	//exhaustruct:optional
	Notify func(workloads.Notice)

	// The computer that runs workloads.
	//exhaustruct:optional
	Hypervisor Hypervisor
	//exhaustruct:optional
	Computer Computer
	//exhaustruct:optional
	Cache Cache
	//exhaustruct:optional
	Models Models
	//exhaustruct:optional
	Faults Faults

	// Local workloads.
	//exhaustruct:optional
	Host Host
	//exhaustruct:optional
	ModelSocket ModelSocket
	//exhaustruct:optional
	DiskSpace DiskSpace
	//exhaustruct:optional
	Signals Signals
	//exhaustruct:optional
	Terminal Terminal
	//exhaustruct:optional
	Repository Repository

	// A named worker.
	//exhaustruct:optional
	Open Open
	//exhaustruct:optional
	Sender Sender
	//exhaustruct:optional
	Folders Folders
	//exhaustruct:optional
	Ends Ends
}

// Hypervisor is the driver that runs virtual machines on this computer.
type Hypervisor interface {
	// Name is what a worker's report calls it, such as vz. It's empty if the
	// computer has none.
	Name() string
	// RunsWorkloads says whether a worker on this computer takes launches.
	RunsWorkloads() bool
}

// Faults names the faults of what a person sees, and reports the ones that last.
// Each error that it returns wraps the given one.
type Faults interface {
	// MainProcessEndsFirst names the end of a workload's main process, which ended
	// every command in the workload.
	MainProcessEndsFirst(err error) error
	// DiskFull names a disk that has no room for a new workload.
	DiskFull(err error) error
	WorkerFaults
}

// WorkerFaults reports the faults that the named worker meets.
type WorkerFaults interface {
	// WorkerIdentity reports that a worker can't get its identity, or has it again.
	WorkerIdentity(ctx context.Context, log *slog.Logger, report IdentityFault)
}

// IdentityFault is one change of a worker's fault with its identity.
type IdentityFault struct {
	// Resolved says that a later try worked. Otherwise, the last one failed.
	Resolved  bool
	Since     time.Time
	Tries     int
	LastError string
}
