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

// CheckWorkloadPlaceholder checks whether the named secret supports a placeholder.
func (g WorkloadGrants) CheckWorkloadPlaceholder(
	ctx context.Context,
	projectID, name string,
) error {
	started, err := g.module.started()
	if err != nil {
		return err
	}

	return started.creator.CheckWorkloadPlaceholder(ctx, projectID, name)
}

// WorkloadPlaceholder generates a substitute for the secret type through its provider.
func (g WorkloadGrants) WorkloadPlaceholder(kind secrets.Type) string {
	started, err := g.module.started()
	if err != nil {
		return ""
	}

	return started.creator.WorkloadPlaceholder(kind)
}
