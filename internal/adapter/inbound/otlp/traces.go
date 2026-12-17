// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package otlp

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
)

type exportRequest struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []struct {
				Name string `json:"name"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

// Traces logs the first span in an OTLP/HTTP JSON export.
func Traces(log *slog.Logger) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			writer.WriteHeader(http.StatusRequestEntityTooLarge)

			return
		}

		var export exportRequest
		if json.Unmarshal(body, &export) != nil {
			writer.WriteHeader(http.StatusBadRequest)

			return
		}

		export.logFirst(req, log)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte("{}"))
	}
}

func (e exportRequest) logFirst(req *http.Request, log *slog.Logger) {
	for _, resource := range e.ResourceSpans {
		for _, scope := range resource.ScopeSpans {
			if len(scope.Spans) > 0 {
				log.InfoContext(req.Context(), "received span", "span", scope.Spans[0].Name)

				return
			}
		}
	}
}
