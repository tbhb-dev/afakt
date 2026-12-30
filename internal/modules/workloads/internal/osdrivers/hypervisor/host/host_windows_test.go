// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host_test

import (
	"errors"
	"fmt"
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
	if vm != nil {
		t.Errorf("Start() = %v; want no VM", vm)
	}

	for call, err := range map[string]error{"CheckHost": checked, "Start": started} {
		if !errors.Is(err, hypervisor.ErrNone) ||
			fmt.Sprint(err) != "local workloads require macOS or Linux" {
			t.Errorf("%s: %v", call, err)
		}
	}

	if len(host.Commands()) != 0 {
		t.Error("Commands() isn't empty on Windows")
	}
}
