// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"log/slog"
	"net/http"

	workloadproxyapi "go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	models "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// build puts the proxy together from its modules.
func build(p cli.Process, log *slog.Logger) (*afaktworkloadproxy.Module, error) {
	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: p.Stdin, Ready: p.Stdout, Log: log,
		Guests: nil, Control: nil, Outside: nil, Roots: nil,
	})
	if err != nil {
		return nil, err
	}

	// Before the module of models, which needs the hosts that get a credential.
	err = proxy.ShutIn()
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

	err = proxy.RegisterSupervisor(serveOrders)
	if err != nil {
		return nil, err
	}

	return proxy, nil
}

// serveOrders serves the supervisor's orders on the containers in the guest.
func serveOrders(containers workloads.GuestContainers) (http.Handler, error) {
	orders, err := workloadproxyapi.New(workloadproxyapi.Deps{Containers: containers})
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	orders.RegisterHTTP(mux)

	return mux, nil
}
