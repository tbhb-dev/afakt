// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !cgo

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import "go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"

// New returns this system's driver. A build without cgo can't use
// Virtualization.framework, so it gets None, whose CheckHost says nothing about
// this Mac. A program without cgo that needs to know has to ask afakt-workload.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, _ string) hypervisor.Driver { return hypervisor.None{} }

// Commands returns the modes that afakt-workload offers without cgo on macOS.
func Commands() map[string]hypervisor.Command { return nil }

// IsolationLevel is empty: macOS runs workloads with the isolation that afakt gives
// by default.
func IsolationLevel() string { return "" }

// TakesLaunches says whether a worker here takes launches, after its check of this
// computer returned checked.
func TakesLaunches(checked error) bool { return checked == nil }
