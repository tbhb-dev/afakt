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
	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

// build puts the proxy together from its modules.
func build(process cli.Process, log *slog.Logger) (*afaktworkloadproxy.Module, error) {
	link := serverlink.New(serverlink.Config{Clock: serverlink.SystemClock{}, Log: log})

	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: process.Stdin, Ready: process.Stdout, Log: log, Link: link,
		Guests: nil, Control: nil, Servers: nil, Outside: nil, Roots: nil, Shield: nil,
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

	err = proxy.RegisterSupervisor(serveOrders(link))
	if err != nil {
		return nil, err
	}

	return proxy, nil
}

// serveOrders serves the supervisor's orders on the containers in the guest, on the name servers that the guest's
// lookups go to, and on the link to the server.
func serveOrders(
	link *serverlink.Link,
) func(workloads.GuestContainers, workloads.HostNameServers) (http.Handler, error) {
	return func(
		containers workloads.GuestContainers, servers workloads.HostNameServers,
	) (http.Handler, error) {
		orders, err := workloadproxyapi.New(workloadproxyapi.Deps{
			Containers: containers, NameServers: servers, Server: link,
		})
		if err != nil {
			return nil, err
		}

		mux := http.NewServeMux()
		orders.RegisterHTTP(mux)

		return mux, nil
	}
}
