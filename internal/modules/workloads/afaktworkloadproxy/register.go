// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"maps"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
)

// RegisterModels gives the proxy what the module models has: the workload's certificate authority, and the endpoint of
// llm.afakt.internal, which also ends the encryption for the hosts of [Module.Hosts]. Call it before Run.
func (m *Module) RegisterModels(models connections.Models) { m.models = models }

// Hosts returns the hosts that get a credential, each with what answers its requests. The endpoint of the module models
// serves them.
func (m *Module) Hosts() map[string]http.Handler { return maps.Clone(m.brokered) }

// Workload returns what the module models needs from the handover: the workload's ID, its model profile, and the path
// of the server's socket.
func (m *Module) Workload() (string, string, string) {
	return m.document.WorkloadID, m.document.LLMProfile, m.document.ServerSocket
}
