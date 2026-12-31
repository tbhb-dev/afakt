// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"fmt"
	"maps"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// RegisterModels gives the proxy the model proxy of the module models, which also ends the encryption for the hosts of
// [Module.Hosts]. Call it before Run.
func (m *Module) RegisterModels(models connections.Models) { m.models = models }

// RegisterSupervisor gives the proxy what serves the supervisor's orders: the handler that serve makes for the
// containers in the guest, and for the name servers that the guest's lookups go to. Call it before Run.
func (m *Module) RegisterSupervisor(
	serve func(workloads.GuestContainers, workloads.HostNameServers) (http.Handler, error),
) error {
	handler, err := serve(m.containers, m.lookups)
	if err != nil {
		return err
	}


	m.supervisor = handler

	return nil
}

// Hosts returns the hosts that get a credential, each with what answers its requests. The model proxy of the module
// models serves them.
func (m *Module) Hosts() map[string]http.Handler { return maps.Clone(m.brokered) }

// Workload returns what the module models needs from the handover: the workload's ID, its model profile, and what
// opens a connection to the server's socket. That refuses a socket that another user listens on.
func (m *Module) Workload() (string, string, func(context.Context) (net.Conn, error)) {
	socket := m.document.ServerSocket

	return m.document.WorkloadID, m.document.LLMProfile, func(ctx context.Context) (net.Conn, error) {
		conn, err := sockets.Dial(ctx, socket)
		if err != nil {
			return nil, fmt.Errorf("connect to the model link: %w", err)
		}

		err = sockets.CheckPeer(conn)
		if err != nil {
			_ = conn.Close()

			return nil, err
		}

		return conn, nil
	}
}
