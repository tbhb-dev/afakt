// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import "go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, _ string) hypervisor.Driver { return hypervisor.None{} }

// Commands returns the modes that afakt-workload offers on Windows.
func Commands() map[string]hypervisor.Command { return nil }
