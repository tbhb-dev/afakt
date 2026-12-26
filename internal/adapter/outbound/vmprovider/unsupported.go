// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package vmprovider

import (
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Serve reports that this build has no virtualization backend.
func Serve(Connect, func(dir string) port.VMDriver) error { return workload.ErrUnsupported }
