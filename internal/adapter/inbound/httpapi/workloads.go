// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

func (s *Server) registerWorkloads(mux *http.ServeMux, log *slog.Logger, uid int) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register workloads: %w", err)
	}

	const specLimit = 256 << 10

	handle := secretRoutes(mux, log, uid)
	handle(
		"GET /api/v1/workloads/{id}",
		func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
			identifier, err := typeid.Parse("workload", request.PathValue("id"))
			if err != nil {
				return 0, nil, errInvalidRequest
			}

			record, err := s.ReadWorkload(request.Context(), s.Project, identifier)
			if err != nil {
				return 0, nil, &profileError{"read workload " + identifier, "", err}
			}

			spec, err := wirecheck.Decode[serverv1.WorkloadSpec](
				checker.Within(specLimit), "WorkloadSpec", []byte(record.Spec),
			)
			if err != nil {
				return 0, nil, &profileError{"invalid spec for " + identifier, "", err}
			}

			view := serverv1.Workload{
				Id: record.ID, Name: nil, Spec: spec, State: serverv1.WorkloadState(record.State),
			}
			if record.Name != "" {
				view.Name = &record.Name
			}

			return http.StatusOK, view, nil
		},
	)

	return nil
}
