// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"fmt"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
)

// The computer that runs this may lack Hyper-V, and then both say what's missing.
func TestCheckWorkloads(t *testing.T) {
	t.Parallel()

	got, want := osdrivers.CheckWorkloads(), host.New("", "").CheckHost(t.Context())
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("CheckWorkloads() = %v; want the driver's %v", got, want)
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
