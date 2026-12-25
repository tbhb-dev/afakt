// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin || !cgo

package vmprovider

import "go.tbhb.dev/afakt/internal/domain/workload"

// Serve reports that this build has no virtualization backend.
func Serve(Connect) error { return workload.ErrUnsupported }
