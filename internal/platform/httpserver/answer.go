// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What the server keeps of an answer for its record of the request.

package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"slices"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

// ended records how a request of the route with pattern ended.
func (s *Server) ended(
	ctx context.Context,
	record *telemetry.Request,
	response *answer,
	pattern string,
) {
	if response.status == 0 && !response.cut {
		response.status = http.StatusOK // net/http sends it for a handler that wrote nothing.
	}

	level := slog.LevelInfo
	if response.status < http.StatusBadRequest && slices.Contains(s.opts.Frequent, pattern) {
		level = slog.LevelDebug
	}

	var fields []slog.Attr

	claims, source := agentheader.FromContext(ctx)
	if source == agentheader.Client {
		fields = agentAttrs(claims)
	}

	record.End(ctx, s.log, level, response.status, response.code, fields...)
}

// answer knows whether an answer has started, and with what.
type answer struct {
	http.ResponseWriter

	status   int                           //exhaustruct:optional // 0 until it starts.
	code     string                        //exhaustruct:optional // Of its problem, if it is one.
	cut      bool                          //exhaustruct:optional // Nothing more of it goes out.
	streamed func(status int, code string) //exhaustruct:optional // Nil unless the route streams.
}

// Problem keeps the code of the problem that the answer is.
func (a *answer) Problem(code string) { a.code = code }

// WriteHeader starts the answer, unless the status only informs.
func (a *answer) WriteHeader(status int) {
	if status >= http.StatusOK {
		a.start(status)
	}

	a.ResponseWriter.WriteHeader(status)
}

func (a *answer) Write(data []byte) (int, error) {
	a.start(http.StatusOK)

	return a.ResponseWriter.Write(data)
}

// Flush sends what the handler has written.
func (a *answer) Flush() {
	a.start(http.StatusOK)
	// The writers of net/http can all flush.
	_ = http.NewResponseController(a.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach net/http's writer.
func (a *answer) Unwrap() http.ResponseWriter { return a.ResponseWriter }

// start notes the status of an answer that starts.
func (a *answer) start(status int) {
	if a.status != 0 {
		return
	}

	a.status = status

	if a.streamed != nil {
		a.streamed(status, a.code)
	}
}
