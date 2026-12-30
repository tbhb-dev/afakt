// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, _ string) hypervisor.Driver {
	var none driver

	return none
}

// Commands returns the modes that afakt-workload offers on Windows.
func Commands() map[string]hypervisor.Command { return nil }

// driver is [hypervisor.None] that says which systems run local workloads.
type driver struct{ hypervisor.None }

// CheckHost returns an error that matches [hypervisor.ErrNone].
func (driver) CheckHost(context.Context) error { return systemError{} }

// Start returns the error of CheckHost and no VM.
//
//nolint:ireturn // The stand-in has the same method as every real Driver.
func (driver) Start(context.Context, workloads.Machine) (hypervisor.VM, error) {
	return nil, systemError{}
}

// systemError is [hypervisor.ErrNone] with the text that a person reads on Windows.
type systemError struct{}

func (systemError) Error() string { return "local workloads require macOS or Linux" }

func (systemError) Unwrap() error { return hypervisor.ErrNone }
