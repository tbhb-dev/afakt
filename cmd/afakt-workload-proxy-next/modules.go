// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"log/slog"
	"net/http"

	workloadproxyapi "go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	models "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// build puts the proxy together from its modules.
func build(p cli.Process, log *slog.Logger) (*afaktworkloadproxy.Module, error) {
	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: p.Stdin, Log: log,
		Guest: nil, Control: nil, Outside: nil, Roots: nil,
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

	orders, err := workloadproxyapi.New(workloadproxyapi.Deps{
		Containers: proxy.Containers(), NameServers: proxy.NameServers(),
	})
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	orders.RegisterHTTP(mux)
	proxy.RegisterSupervisor(mux)

	return proxy, nil
}
