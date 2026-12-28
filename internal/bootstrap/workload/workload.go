// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload wires up the afakt-workload program with what the target
// operating system offers.
package workload

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/driver/hypervisor/host"
)

// Commands returns the commands of afakt-workload on this operating system.
func Commands() map[string]hypervisor.Command { return host.Commands() }

// Status is the process status of afakt-workload for the error of [Run].
func Status(err error) int { return vmprovider.Status(err) }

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

// ConnectModel starts the workload's model proxy, and gives the container the
// proxy's name, its certificate and the variables. The returned function stops it.
func ConnectModel(
	workloadID string, model vmprovider.Model, config *supervisor.Config,
) (func(), error) {
	provider, tokenHosts, err := app.Model(model.Profile)
	if err != nil {
		return nil, errors.Join(err)
	}

	log, file, err := supervisor.NewModelLog(model.Log)
	if err != nil {
		return nil, errors.Join(err)
	}

	link := llmlink.NewLocal(log, model.Socket, workloadID, model.Profile)

	proxy, certificate, err := llmproxy.Open(link, tokenHosts...)
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}

	supervisor.AllowModel(&config.Create, provider, certificate)
	config.Dial = app.NewModelDialer(log, proxy, config.Dial, tokenHosts...)

	ctx, cancel := context.WithCancel(context.Background())

	var running sync.WaitGroup

	running.Go(func() { proxy.Run(ctx) })

	return func() {
		cancel()
		running.Wait()

		_ = file.Close()
	}, nil
}
