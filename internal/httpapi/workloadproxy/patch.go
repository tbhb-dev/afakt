// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadproxy

import (
	"net/http"
	"strconv"

	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// MakePatch answers with the whole patch of the workspace, or with why there's
// none. The length in the header tells the supervisor of an answer that's cut short.
func (h *Handler) MakePatch(writer http.ResponseWriter, request *http.Request) {
	var order api.PatchOrder

	if !accept(writer, request, &order) {
		return
	}

	patch, err := h.containers.Patch(request.Context(), order.From)
	if err != nil {
		refuse(writer, err)

		return
	}

	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Content-Length", strconv.Itoa(len(patch)))
	writer.WriteHeader(http.StatusOK)

	_, _ = writer.Write(patch) // The supervisor is gone, and there's nobody to tell.
}
