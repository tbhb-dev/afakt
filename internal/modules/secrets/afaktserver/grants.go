// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import "go.tbhb.dev/afakt/internal/modules/secrets/internal/wiring"

// ForGateway returns what the LLM gateway gets, which models needs.
func (m *Module) ForGateway() *wiring.GatewayGrants {
	return wiring.NewGatewayGrants(&m.services)
}

// ForWorkloads returns what the part of the server that runs workloads gets.
func (m *Module) ForWorkloads() *wiring.WorkloadGrants {
	return wiring.NewWorkloadGrants(&m.services)
}

// ForIdentity returns what the module of identity gets: a place for the server's keys.
func (m *Module) ForIdentity() *wiring.ServerKeys { return wiring.NewServerKeys(&m.services) }
