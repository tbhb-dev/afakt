// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"log/slog"

	models "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// build puts the proxy together from its modules.
func build(p cli.Process, log *slog.Logger) (*afaktworkloadproxy.Module, error) {
	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: p.Stdin, Ready: p.Stdout, Log: log,
		Guest: nil, Control: nil, Outside: nil, Roots: nil, Shield: nil,
	})
	if err != nil {
		return nil, err
	}

	id, profile, server := proxy.Workload()

	model, err := models.New(models.Deps{
		Log: log, WorkloadID: id, Profile: profile, Server: server, Hosts: proxy.Hosts(),
	})
	if err != nil {
		return nil, err
	}

	proxy.RegisterModels(model)

	return proxy, nil
}
