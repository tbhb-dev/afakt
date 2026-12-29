// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var digestSpelling = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// registerContent adds the routes of the inputs and outputs of workloads, for the
// same callers as RegisterSecrets. The end of ctx also ends an upload.
func (s *Server) registerContent(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger, uid int,
) {
	secretRoutes(mux, log, uid)("POST /api/v1/workload-inputs", func(
		writer http.ResponseWriter, request *http.Request,
	) (int, any, error) {
		size, digest, err := inputQuery(request.URL.RawQuery)
		if err != nil {
			return 0, nil, err
		}

		// ServeListener's limits are for short requests. Only a test's writer has
		// no deadlines to move.
		control := http.NewResponseController(writer)
		_ = control.SetReadDeadline(time.Now().Add(workload.ContentWriteTime))
		_ = control.SetWriteDeadline(time.Now().Add(workload.ContentWriteTime + timeout))

		use, cancel := context.WithCancel(request.Context())
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		//nolint:contextcheck // The request's context, which ctx also ends.
		ref, err := s.Content.StoreInput(use, size, digest, request.Body)
		if err != nil {
			return 0, nil, &profileError{"store a workload input", "", err}
		}

		return http.StatusCreated, serverv1.WorkloadContentRef{
			Id: ref.ID, Size: int(ref.Size), Digest: ref.Digest,
		}, nil
	})
}

// inputQuery returns the size and digest that the caller gives for the body.
func inputQuery(raw string) (int64, string, error) {
	query, err := url.ParseQuery(raw)
	if err != nil || len(query) != 2 || len(query["size"]) != 1 || len(query["digest"]) != 1 {
		return 0, "", errInvalidRequest
	}

	size, err := strconv.ParseUint(query.Get("size"), 10, 63)
	if err != nil || !digestSpelling.MatchString(query.Get("digest")) {
		return 0, "", errInvalidRequest
	}

	return int64(size), query.Get("digest"), nil
}
