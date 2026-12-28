// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package vmprovider

import (
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
)

// Serve reports that this build has no virtualization backend.
func Serve(Connect, func(dir string) hypervisor.Driver) error { return workload.ErrUnsupported }
