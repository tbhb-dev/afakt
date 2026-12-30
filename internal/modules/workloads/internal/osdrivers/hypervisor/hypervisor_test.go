// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hypervisor_test

import (
	"errors"
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

func TestNone(t *testing.T) {
	t.Parallel()

	var (
		driver  hypervisor.None
		machine workloads.Machine
	)

	if got := driver.Name(); got != "none" {
		t.Errorf("Name() = %q; want %q", got, "none")
	}

	err := driver.CheckHost(t.Context())
	if !errors.Is(err, hypervisor.ErrNone) {
		t.Errorf("CheckHost() = %v; want %v", err, hypervisor.ErrNone)
	}

	vm, err := driver.Start(t.Context(), machine)
	if vm != nil || !errors.Is(err, hypervisor.ErrNone) {
		t.Fatalf("Start() = %v, %v; want nil, %v", vm, err, hypervisor.ErrNone)
	}
}
