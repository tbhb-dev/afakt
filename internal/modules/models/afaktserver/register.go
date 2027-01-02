// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import (
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

// ServeModelRequest answers the model request of a caller that the server has
// checked, through the module's LLM gateway. The workload and its LLM profile
// come from that check, and none of them from the request.
func (m *Module) ServeModelRequest(
	writer http.ResponseWriter, request *http.Request, workloadID, profile string,
) {
	llmlink.Serve(m.gateway, writer, request, workloadID, profile)
}

// RefuseModelRequest answers, as the gateway does, a model request of a caller that
// the server doesn't accept.
func (m *Module) RefuseModelRequest(
	writer http.ResponseWriter, status int, code, message string,
) {
	app.NewCallerRefusal(status, code, message).Write(writer)
}
