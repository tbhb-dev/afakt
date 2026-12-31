// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkload wires the supervisor of a claimed workload.
package afaktworkload

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/supervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/host"
)

// Serve starts one claimed workload with this system's hypervisor.
func Serve(stderr io.Writer) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate the supervisor program: %w", err)
	}

	supervisor := supervisor.Supervisor{
		Proxy: filepath.Join(filepath.Dir(executable), "afakt-workload-proxy-next"), Stderr: stderr,
	}

	return vmprovider.Serve(supervisor.Supervise, func(dir string) hypervisor.Driver {
		return host.New(executable, dir)
	})
}

// Status returns the exit status of a supervisor.
func Status(err error) int { return vmprovider.Status(err) }

// DriverCommands returns the hypervisor's internal subprocess entry points.
func DriverCommands() map[string]func(context.Context, []string) error {
	commands := host.Commands()
	out := make(map[string]func(context.Context, []string) error, len(commands))

	for name, run := range commands {
		out[name] = run
	}

	return out
}
