// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import (
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/hcs"
)

// New returns this system's driver. The guest's console goes to a file in dir.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, dir string) hypervisor.Driver { return hcs.Driver{Console: hcs.ConsoleFile(dir)} }

// Commands returns the modes that afakt-workload offers on Windows.
func Commands() map[string]hypervisor.Command { return nil }

// IsolationLevel is the Hyper-V group's: without afakt's VM service, the worker's
// account controls every virtual machine on its computer.
func IsolationLevel() string { return workloads.HyperVGroup }

// TakesLaunches says whether a worker here takes launches, after its check of this
// computer returned checked.
func TakesLaunches(checked error) bool { return checked == nil }
