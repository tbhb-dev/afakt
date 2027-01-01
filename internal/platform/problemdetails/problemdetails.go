// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package problemdetails writes why a request failed as an application/problem+json document
// (RFC 9457). No answer of it quotes the request.
package problemdetails

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/errs"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

// ContentType is the media type of a problem document.
const ContentType = "application/problem+json"

var _ error = (*http.MaxBytesError)(nil) // Tells errortype how net/http uses it.

// Field says what's wrong with one field of a request. A person reads both, so neither
// has a value from the request.
type Field struct{ Name, Detail string }

// Error is a failure that its maker marked for people: they read its code, its detail, and
// its fields as they are.
type Error struct {
	errs.CodeError // The code and the detail.

	Status int     //exhaustruct:optional
	Fields []Field //exhaustruct:optional
}

// New returns a failure with a status from 400 to 599, a code such as NotFound, and a
// detail for people. The code and the detail never come from a request or another error.
func New(status int, code, detail string, fields ...Field) *Error {
	return &Error{Code: code, Message: detail, Status: status, Fields: fields}
}

// Error returns the code and the detail, for a log.
func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Unwrap returns the code and the detail.
func (e *Error) Unwrap() error { return &e.CodeError }

// Errors has the two error handlers of a server that oapi-codegen generates.
type Errors struct{ Log *slog.Logger }

// Request answers a request that doesn't decode, or that a server refuses before it reads
// it. It logs nothing, because the error of a decoder can quote the request.
func (e Errors) Request(writer http.ResponseWriter, request *http.Request, err error) {
	problem, marked := find(err)
	if !marked {
		problem = New(http.StatusBadRequest, "InvalidRequest", "the request isn't valid")
	}

	write(request.Context(), writer, problem)
}

// Response answers the error of a method. An error that nobody marked for people gets a
// fixed answer with status 500. For a failure of the server (status 500 or above), the whole
// error goes to the log and never into the answer, so no error may contain a secret.
func (e Errors) Response(writer http.ResponseWriter, request *http.Request, err error) {
	problem, marked := find(err)
	if !marked {
		problem = New(http.StatusInternalServerError, "InternalError",
			"the server's log says what failed")
	}

	trace := write(request.Context(), writer, problem)
	if problem.Status >= http.StatusInternalServerError {
		e.Log.ErrorContext(request.Context(), "request failed", "error", err, "trace_id", trace)
	}
}

// find returns the problem that err has, or that a body over its limit is.
func find(err error) (*Error, bool) {
	problem, ok := errors.AsType[*Error](err)
	if ok && problem.Status >= http.StatusBadRequest && problem.Status < 600 {
		return problem, true
	}

	if _, large := errors.AsType[*http.MaxBytesError](err); large {
		return New(http.StatusRequestEntityTooLarge, "RequestTooLarge",
			"the request is too large"), true
	}

	return nil, false
}

type fieldError struct {
	Field  string `json:"field"`
	Detail string `json:"detail"`
}

// write answers with problem to the request of ctx, and returns the trace ID of the answer.
func write(ctx context.Context, writer http.ResponseWriter, problem *Error) string {
	// The server keeps the code for its record of the request.
	if kept, ok := writer.(interface{ Problem(code string) }); ok {
		kept.Problem(problem.Code)
	}

	traceID := telemetry.TraceID(ctx)
	// These are the fields of Error in api/common/v1/schemas.
	body := map[string]any{
		"title": http.StatusText(problem.Status), "status": problem.Status,
		"detail": problem.Message, "code": problem.Code, "traceID": traceID,
	}

	fields := make([]fieldError, 0, len(problem.Fields))
	for _, field := range problem.Fields {
		fields = append(fields, fieldError{Field: field.Name, Detail: field.Detail})
	}

	if len(fields) > 0 {
		body["errors"] = fields
	}

	header := writer.Header()
	header.Del("Content-Length") // A handler can have set it for the answer that failed.
	header.Set("Content-Type", ContentType)
	writer.WriteHeader(problem.Status)

	raw, err := json.Marshal(body)
	if err == nil { // It has only texts and numbers.
		_, _ = writer.Write(raw) // The caller has gone if this fails.
	}

	return traceID
}
