// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovidertest_test

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestVMProviders(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	for name, provider := range map[string]*vmprovidertest.VMProvider{
		"fake":    vmprovidertest.NewFake(7),
		"process": vmprovidertest.NewProcessVMProvider(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			vmprovidertest.Run(t, vmprovidertest.Fixture{
				Timeout:    0,
				VMProvider: provider,
				Spec:       spec,
				Echo: workload.Command{
					TTY:  false,
					Size: nil,
					Dir:  "",
					Env:  nil,
					Args: []string{"sh", "-c", "cat; exit 7"},
				},
				Block: workload.Command{
					TTY:  false,
					Size: nil,
					Dir:  "",
					Env:  nil,
					Args: []string{"cat"},
				},
				Listen: func(_ context.Context, _ port.Guest, on bool) error {
					if on {
						provider.Events <- workload.PortListening{Port: 8080}
					} else {
						provider.Events <- workload.PortClosed{Port: 8080}
					}

					return nil
				},
			})
		})
	}
}
