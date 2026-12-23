// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin && cgo

package vz_test

import (
	"errors"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vz"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A negative size would wrap around to a huge one.
func TestStartRefusesSize(t *testing.T) {
	t.Parallel()

	for _, spec := range []workload.Machine{
		{VCPUs: -1, MemoryBytes: 1 << 30},
		{VCPUs: 1, MemoryBytes: -1},
	} {
		var driver vz.Driver

		vm, err := driver.Start(t.Context(), spec)
		if vm != nil || !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("%+v: %v, %v", spec, vm, err)
		}
	}
}
