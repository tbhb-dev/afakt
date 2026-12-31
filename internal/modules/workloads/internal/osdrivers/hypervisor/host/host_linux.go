// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import (
	"path/filepath"
	"runtime"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/linux/cloudhypervisor"
)

// New returns this system's driver. It can't fail, so that Start reports what's missing.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(launcher, dir string) hypervisor.Driver {
	return pick(runtime.GOARCH, launcher, dir)
}

//nolint:ireturn // Callers must not see which system's driver they have.
func pick(arch, launcher, dir string) hypervisor.Driver {
	if arch == "amd64" {
		return cloudhypervisor.New(
			filepath.Join(filepath.Dir(launcher), "cloud-hypervisor"), launcher, dir,
		)
	}

	return hypervisor.None{}
}

// Commands returns the modes that afakt-workload offers on Linux.
func Commands() map[string]hypervisor.Command {
	return cloudhypervisor.Commands()
}

// IsolationLevel is empty: Linux runs workloads with the isolation that afakt gives
// by default.
func IsolationLevel() string { return "" }

// TakesLaunches says whether a worker here takes launches, after its check of this
// computer returned checked.
func TakesLaunches(checked error) bool { return checked == nil }
