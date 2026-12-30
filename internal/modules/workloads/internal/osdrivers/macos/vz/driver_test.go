// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin && cgo

package vz_test

import (
	"errors"
	"os"
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/macos/vz"
)

// The answer depends on the Mac, but a refusal names what's missing.
func TestCheckHost(t *testing.T) {
	t.Parallel()

	var driver vz.Driver

	err := driver.CheckHost(t.Context())
	if err != nil && !errors.Is(err, vz.ErrUnavailable) {
		t.Errorf("CheckHost() = %v; want nil or %v", err, vz.ErrUnavailable)
	}
}

// A negative size would wrap around to a huge one.
func TestStartRefusesSize(t *testing.T) {
	t.Parallel()

	for _, spec := range []workloads.Machine{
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
