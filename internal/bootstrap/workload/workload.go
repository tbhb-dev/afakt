// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload wires up the afakt-workload program with what the target
// operating system offers.
package workload

import (
	"log/slog"
	"net/netip"

	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/driver/hypervisor/host"
)

// Commands returns the commands of afakt-workload on this operating system.
func Commands() map[string]hypervisor.Command { return host.Commands() }

// Run supervises one workload.
func Run() error {
	connect := vmprovider.Connect{Local: ConnectPublic, Model: ConnectModel}

	//nolint:wrapcheck // Launch says what failed.
	return supervisor.Launch(func(launcher string) error {
		return vmprovider.Serve(connect, func(dir string) hypervisor.Driver {
			return host.New(launcher, dir)
		})
	})
}

// ConnectPublic installs the default public egress dialer for a local workload.
func ConnectPublic(config *supervisor.Config, allowed ...netip.AddrPort) {
	var defaults egress.Config

	defaults.Policy = egress.NewPolicy(nil, allowed...)
	config.Dial = app.NewPublicDialer(slog.Default(), egress.New(defaults))
}
