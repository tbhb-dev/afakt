// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sandboxtest_test

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/sandbox/sandboxtest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/sandbox"
)

func TestDrivers(t *testing.T) {
	t.Parallel()

	var spec sandbox.SandboxSpec

	for name, driver := range map[string]*sandboxtest.Driver{
		"fake":    sandboxtest.NewFake(7),
		"process": sandboxtest.NewProcessDriver(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sandboxtest.Run(t, sandboxtest.Fixture{
				Driver: driver,
				Spec:   spec,
				Echo: sandbox.Command{
					TTY: false, Dir: "", Env: nil, Args: []string{"sh", "-c", "cat; exit 7"},
				},
				Block: sandbox.Command{TTY: false, Dir: "", Env: nil, Args: []string{"cat"}},
				Listen: func(_ context.Context, _ port.Guest, on bool) error {
					if on {
						driver.Events <- sandbox.PortListening{Port: 8080}
					} else {
						driver.Events <- sandbox.PortClosed{Port: 8080}
					}

					return nil
				},
			})
		})
	}
}
