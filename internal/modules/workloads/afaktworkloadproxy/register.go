// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/lookups"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// RegisterModels gives the proxy the model proxy of the module models, which also ends the encryption for the hosts of
// [Module.Hosts]. Call it before Run.
func (m *Module) RegisterModels(models connections.Models) { m.models = models }

// NameServers returns what takes the host's name servers from the supervisor.
func (m *Module) NameServers() *lookups.Lookups { return m.lookups }

// Containers returns what the supervisor's orders work on.
func (m *Module) Containers() *Containers { return m.containers }

// RegisterSupervisor gives the proxy what serves the supervisor's orders from [Module.Containers]. Call it before Run.
func (m *Module) RegisterSupervisor(handler http.Handler) { m.supervisor = handler }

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

		err = sockets.CheckPeer(conn, os.Geteuid(), sockets.Peer)
		if err != nil {
			_ = conn.Close()

			return nil, err
		}

		return conn, nil
	}
}
