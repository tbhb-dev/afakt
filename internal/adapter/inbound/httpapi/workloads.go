// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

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

			record, err := s.ReadWorkload.Record(request.Context(), s.Project, identifier)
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

	handle("GET /api/v1/workloads/{id}/starts/{start}", s.getWorkloadStart(checker))

	return nil
}

func (s *Server) getWorkloadStart(checker *wirecheck.Checker) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		parent, parentErr := typeid.Parse("workload", request.PathValue("id"))

		identifier, err := typeid.Parse("workload_start", request.PathValue("start"))
		if parentErr != nil || err != nil {
			return 0, nil, errInvalidRequest
		}

		start, err := s.ReadWorkload.Start(request.Context(), s.Project, parent, identifier)
		if err != nil {
			return 0, nil, &profileError{"read workload start " + identifier, "", err}
		}

		view := serverv1.WorkloadStart{
			Id:             start.ID,
			WorkloadId:     start.WorkloadID,
			CreatedAt:      start.CreatedAt.UTC().Format(time.RFC3339Nano),
			Command:        nil,
			ActiveDeadline: nil,
			Exclusive:      start.Exclusive,
			ExclusiveText:  start.ExclusiveText,
		}
		if start.ActiveDeadline > 0 {
			deadline := strings.Replace(start.ActiveDeadline.String(), "h0m0s", "h", 1)
			view.ActiveDeadline = &deadline
		}

		// Check the original values before a typed decode can turn null into "".
		var command any

		data := []byte(start.Command)

		err = json.Unmarshal(data, &command)
		if err == nil {
			err = checker.Validate("WorkloadCommand", command)
		}

		if err == nil {
			err = json.Unmarshal(data, &view.Command)
		}

		if err != nil {
			return 0, nil, &profileError{"invalid command for " + identifier, "", err}
		}

		return http.StatusOK, view, nil
	}
}
