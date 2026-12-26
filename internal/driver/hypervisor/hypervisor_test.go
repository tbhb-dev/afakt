// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hypervisor_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
)

func TestNone(t *testing.T) {
	t.Parallel()

	var (
		driver  hypervisor.None
		machine workload.Machine
	)

	if got := driver.Name(); got != "none" {
		t.Errorf("Name() = %q; want %q", got, "none")
	}

	vm, err := driver.Start(t.Context(), machine)
	if vm != nil || !errors.Is(err, hypervisor.ErrNone) {
		t.Fatalf("Start() = %v, %v; want nil, %v", vm, err, hypervisor.ErrNone)
	}
}
