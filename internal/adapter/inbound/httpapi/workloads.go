// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

			spec, err := decodeSpec(checker.Within(specLimit), record.Spec)
			if err != nil {
				return 0, nil, &profileError{"invalid spec for " + identifier, "", err}
			}

			view := serverv1.Workload{
				Id: record.ID, Name: nil, Spec: spec, Reason: nil,
				State: serverv1.WorkloadState(serverv1.Value(record.State)),
			}
			if record.Name != "" {
				view.Name = &record.Name
			}

			view.Reason = optional(serverv1.Value(record.Reason))

			return http.StatusOK, view, nil
		},
	)

	handle("GET /api/v1/workloads/{id}/starts/{start}", s.getWorkloadStart(checker))
	handle("POST /api/v1/workloads/{id}/starts/{start}/stop", s.stopWorkloadStart(checker))

	return nil
}

var errStoredSpec = errors.New("the stored spec has no type")

// decodeSpec reads a stored spec as the API shows it. The database has the type as the
// domain writes it, so it gets the API's spelling before the schema checks it.
func decodeSpec(
	checker *wirecheck.Checker, stored workload.StoredSpec,
) (serverv1.WorkloadSpec, error) {
	var (
		spec     map[string]jsontext.Value
		kind     string
		answered serverv1.WorkloadSpec
	)

	err := json.Unmarshal([]byte(stored), &spec)
	if err == nil {
		err = json.Unmarshal(spec["type"], &kind) // It fails for a missing type.
	}

	if err != nil || spec == nil {
		return answered, fmt.Errorf("read the stored spec: %w", errors.Join(errStoredSpec, err))
	}

	spec["type"], err = json.Marshal(serverv1.Value(kind))
	if err != nil {
		return answered, fmt.Errorf("write the type of the spec: %w", err)
	}

	data, err := json.Marshal(spec)
	if err != nil {
		return answered, fmt.Errorf("write the spec: %w", err)
	}

	answered, err = wirecheck.Decode[serverv1.WorkloadSpec](checker, "WorkloadSpec", data)
	if err != nil {
		return answered, fmt.Errorf("check the spec: %w", err)
	}

	return answered, nil
}

// stopWorkloadStart records a stop, and answers with the start as it is then.
func (s *Server) stopWorkloadStart(checker *wirecheck.Checker) secretHandler {
	get := s.getWorkloadStart(checker)

	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		parent, parentErr := typeid.Parse("workload", request.PathValue("id"))
		identifier, startErr := typeid.Parse("workload_start", request.PathValue("start"))

		grace, err := stopGrace(checker, request)
		if errors.Join(parentErr, startErr, err) != nil {
			return 0, nil, errInvalidRequest
		}

		err = s.Stops.StopStart(request.Context(), s.Project, parent, identifier, grace)
		if err != nil {
			return 0, nil, &profileError{"stop workload start " + identifier, "", err}
		}

		return get(writer, request)
	}
}

// stopGrace reads the body of a stop, which can be empty.
func stopGrace(checker *wirecheck.Checker, request *http.Request) (time.Duration, error) {
	const limit = 1 << 10

	raw, err := io.ReadAll(io.LimitReader(request.Body, limit+1))
	if err != nil || len(raw) > limit || request.URL.RawQuery != "" {
		return 0, errInvalidRequest
	}

	if len(raw) == 0 {
		return worker.DefaultTerminationGrace, nil
	}

	asked, err := wirecheck.Decode[serverv1.WorkloadStopRequest](
		checker, "WorkloadStopRequest", raw,
	)
	if err != nil {
		return 0, errInvalidRequest
	}

	if asked.TerminationGrace == nil {
		return worker.DefaultTerminationGrace, nil
	}

	grace, err := time.ParseDuration(*asked.TerminationGrace)

	return grace, errors.Join(err)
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

		view := startView(start)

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
