// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker

import (
	"context"
	"errors"
	"testing"

	vmm "go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
)

var (
	errMissingSupervisor = errors.New("supervisor binary missing")
	errMissingHypervisor = errors.New("hypervisor unavailable")
)

type fakeDriver struct {
	vmm.None

	name  string
	check error
}

func (d fakeDriver) Name() string                    { return d.name }
func (d fakeDriver) CheckHost(context.Context) error { return d.check }

// Never: a worker that takes workloads and can't run them, because its hypervisor
// or supervisor is missing. A worker whose hypervisor is ready takes workloads with
// no socket to the server.
func TestCheckHostHypervisor(t *testing.T) {
	t.Parallel()

	const driverName = "cloud-hypervisor"

	for name, row := range map[string]struct {
		binaryErr error
		driver    vmm.Driver
		wantName  string
		wantReady bool
	}{
		"ready hypervisor": {
			binaryErr: nil,
			driver:    fakeDriver{None: vmm.None{}, name: driverName, check: nil},
			wantName:  driverName,
			wantReady: true,
		},
		"missing hypervisor": {
			binaryErr: nil,
			driver:    fakeDriver{None: vmm.None{}, name: driverName, check: errMissingHypervisor},
			wantName:  driverName,
			wantReady: false,
		},
		"no driver": {
			binaryErr: nil,
			driver:    vmm.None{},
			wantName:  "",
			wantReady: false,
		},
		"missing supervisor binary": {
			binaryErr: errMissingSupervisor,
			driver:    fakeDriver{None: vmm.None{}, name: driverName, check: nil},
			wantName:  driverName,
			wantReady: false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := checkHostHypervisor(
				t.Context(),
				func() (string, error) { return "/bin/afakt-workload-next", row.binaryErr },
				func(string, string) vmm.Driver { return row.driver },
			)
			if got.Name() != row.wantName || got.RunsWorkloads() != row.wantReady {
				t.Errorf("got (%q, ready=%t), want (%q, ready=%t)",
					got.Name(), got.RunsWorkloads(), row.wantName, row.wantReady)
			}
		})
	}
}
