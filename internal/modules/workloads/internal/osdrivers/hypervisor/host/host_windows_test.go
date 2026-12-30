// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host_test

import (
	"errors"
	"fmt"
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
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
