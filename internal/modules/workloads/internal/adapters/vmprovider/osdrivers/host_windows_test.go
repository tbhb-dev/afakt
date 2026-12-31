// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	if err := osdrivers.CheckWorkloads(); err == nil {
		t.Fatal("CheckWorkloads() = nil on windows; want error")
	}
}

func TestVMImageName(t *testing.T) {
	t.Parallel()

	for arch, want := range map[string]string{"amd64": "hyperv-amd64", "arm64": "hyperv-arm64"} {
		if got := osdrivers.VMImageName(arch); got != want {
			t.Errorf("VMImageName(%q) = %q; want %q", arch, got, want)
		}
	}
}
