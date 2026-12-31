// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

// New returns this system's driver.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, _ string) hypervisor.Driver { return None{} }

// Commands returns the modes that afakt-workload offers on Windows.
func Commands() map[string]hypervisor.Command { return nil }

// TakesLaunches says whether a worker here takes launches, after its check of this
// computer returned checked. It does also without a VM driver: the start of the VM then
// fails, and the server shows the workload as failed rather than waiting. The run
// build-afakt-rfc18-windows-driver-r1 replaces [None], and with it the second case.
func TakesLaunches(checked error) bool {
	return checked == nil || errors.Is(checked, hypervisor.ErrNone)
}

// None is [hypervisor.None] that says which systems run local workloads.
type None struct{ hypervisor.None }

// CheckHost returns an error that matches [hypervisor.ErrNone].
func (None) CheckHost(context.Context) error { return systemError{} }

// systemError is [hypervisor.ErrNone] with the text that a person reads on Windows.
type systemError struct{}

func (systemError) Error() string { return "local workloads require macOS or Linux" }

func (systemError) Unwrap() error { return hypervisor.ErrNone }
