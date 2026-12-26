// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import (
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/driver/windows/hcs"
)

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, dir string) hypervisor.Driver { return hcs.Driver{Dir: dir, Console: nil} }

// Commands returns the modes that afakt-workload offers on Windows.
func Commands() map[string]hypervisor.Command { return nil }
