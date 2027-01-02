// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"maps"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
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

// LLMProfile returns the workload's model profile from the handover, as PROVIDER:NAME, or empty without one. The
// module models needs its provider.
func (m *Module) LLMProfile() string { return m.document.LLMProfile }
