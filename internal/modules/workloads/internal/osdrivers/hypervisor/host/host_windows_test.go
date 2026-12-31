// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host_test

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
)

func TestNoHypervisor(t *testing.T) {
	t.Parallel()

	var machine workloads.Machine

	driver := host.New("", "")
	checked := driver.CheckHost(t.Context())

	vm, started := driver.Start(t.Context(), machine)
	if vm != nil || !errors.Is(started, hypervisor.ErrNone) {
		t.Errorf("Start() = %v, %v; want no VM, %v", vm, started, hypervisor.ErrNone)
	}

	if !errors.Is(checked, hypervisor.ErrNone) ||
		fmt.Sprint(checked) != "local workloads require macOS or Linux" {
		t.Errorf("CheckHost() = %v", checked)
	}

	if len(host.Commands()) != 0 {
		t.Error("Commands() isn't empty on Windows")
	}
}

// Safety: a Windows worker without a VM driver takes a launch, so that it fails and
// doesn't wait. One whose check failed for another reason takes none.
func TestTakesLaunches(t *testing.T) {
	t.Parallel()

	for _, checked := range []error{nil, host.New("", "").CheckHost(t.Context())} {
		if !host.TakesLaunches(checked) {
			t.Errorf("TakesLaunches(%v) = false", checked)
		}
	}

	if host.TakesLaunches(os.ErrNotExist) {
		t.Error("TakesLaunches without a supervisor = true")
	}
}
