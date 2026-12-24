// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"log/slog"
	"net/http"
	"os"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

// RegisterStatus adds the route that says which server this is and how many
// requests it's working on, for the same callers as RegisterSecrets. The mux has
// to stay outside requests.Count, or each answer would count itself.
func RegisterStatus(
	mux *http.ServeMux, log *slog.Logger, version string, requests *Requests, uid int,
) {
	secretRoutes(mux, log, uid)("GET /api/v1/server", func(
		http.ResponseWriter, *http.Request,
	) (int, any, error) {
		return http.StatusOK, serverv1.ServerStatus{
			Version: version, Pid: os.Getpid(), Requests: requests.Running(),
		}, nil
	})
}
