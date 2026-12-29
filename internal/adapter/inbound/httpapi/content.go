// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var digestSpelling = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// outputReadLimit is for the read of up to [workload.MaxOutputReadSize] and the
// parts around it from the store.
const outputReadLimit = 30 * time.Second

// registerContent adds the routes of the inputs and outputs of workloads, for the
// same callers as RegisterSecrets. The end of ctx also ends an upload.
func (s *Server) registerContent(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger, uid int,
) {
	handle := secretRoutes(mux, log, uid)
	handle("GET /api/v1/workloads/{id}/starts/{start}/output/{stream}", s.readOutput)
	handle("POST /api/v1/workload-inputs", func(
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
			return 0, nil, loggable("store a workload input", err)
		}

		return http.StatusCreated, serverv1.WorkloadContentRef{
			Id: ref.ID, Size: int(ref.Size), Digest: ref.Digest,
		}, nil
	})
}

// loggable lets the log say why a request for content failed, if the cause is one
// of afakt's own texts. The content store's errors keep a remote server's words
// and the bytes out. Another cause, such as a database's, stays out of the log.
func loggable(failed string, err error) error {
	for _, own := range []error{
		workload.ErrContentStoreFull, workload.ErrContentStoreUnavailable, workload.ErrContentDamaged,
	} {
		if errors.Is(err, own) {
			return fmt.Errorf("%s: %w", failed, err)
		}
	}

	return &profileError{failed, "", err}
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

// readOutput answers with raw bytes of one output stream. They come from a guest,
// so no browser may guess a type for them, and no log line has any of them.
func (s *Server) readOutput(
	writer http.ResponseWriter, request *http.Request,
) (int, any, error) {
	asked, err := outputQuery(request)
	if err != nil {
		return 0, nil, err
	}

	asked.ProjectID = s.Project

	// Only a test's writer has no deadline to move.
	_ = http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(outputReadLimit))

	use, cancel := context.WithTimeout(request.Context(), outputReadLimit-timeout)
	defer cancel()

	slice, err := s.Content.ReadOutput(use, asked)
	if err != nil {
		return 0, nil, loggable("read the output of "+asked.StartID, err)
	}

	writer.Header().Set("Afakt-Output-End", strconv.FormatInt(slice.End, 10))
	writer.Header().Set("Afakt-Output-State", string(slice.State))

	return http.StatusOK, rawBody(slice.Data), nil
}

// outputQuery reads the start and the stream from the path, and the range from
// the query.
func outputQuery(request *http.Request) (workload.OutputQuery, error) {
	var asked workload.OutputQuery

	query, queryErr := url.ParseQuery(request.URL.RawQuery)
	parent, parentErr := typeid.Parse("workload", request.PathValue("id"))
	start, startErr := typeid.Parse("workload_start", request.PathValue("start"))
	offset, offsetErr := strconv.ParseUint(query.Get("offset"), 10, 62)
	size, sizeErr := strconv.ParseUint(query.Get("size"), 10, 62)
	asked.WorkloadID, asked.StartID = parent, start
	asked.Stream = workload.Stream(request.PathValue("stream"))
	asked.Offset, asked.Size = int64(offset), int64(size)

	once := len(query) == 2 && len(query["offset"]) == 1 && len(query["size"]) == 1
	known := asked.Stream == workload.Stdout || asked.Stream == workload.Stderr

	if errors.Join(queryErr, parentErr, startErr, offsetErr, sizeErr) != nil || !once || !known ||
		size < 1 || size > workload.MaxOutputReadSize {
		return asked, errInvalidRequest
	}

	return asked, nil
}
