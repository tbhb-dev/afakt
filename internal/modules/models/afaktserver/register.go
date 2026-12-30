// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
)

// RegisterHTTP adds the route on which the gateway takes the model requests of local
// workloads. Its caller is a workload's proxy, so mux is the one of the server's local
// socket. That server refuses a connection of another account, and serves HTTP/2
// without TLS.
func (m *Module) RegisterHTTP(mux *http.ServeMux) { llmlink.Handle(mux, m.gateway) }
