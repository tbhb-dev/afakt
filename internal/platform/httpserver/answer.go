// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What the server keeps of an answer for its record of the request.

package httpserver

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"

	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

// ended records how a request of the route with pattern ended.
func (s *Server) ended(
	ctx context.Context,
	record *telemetry.Request,
	response *answer,
	pattern string,
	claims []slog.Attr,
) {
	if response.status == 0 && !response.cut {
		response.status = http.StatusOK // net/http sends it for a handler that wrote nothing.
	}

	level := slog.LevelInfo
	if response.status < http.StatusBadRequest && slices.Contains(s.opts.Frequent, pattern) {
		level = slog.LevelDebug
	}

	record.End(ctx, s.log, level, response.status, response.code, claims...)
}

// answer knows whether an answer has started, and with what.
type answer struct {
	http.ResponseWriter

	status int    //exhaustruct:optional // 0 until it starts.
	code   string //exhaustruct:optional // Of its problem, if it is one.
	cut    bool   //exhaustruct:optional // Nothing more of it goes out.
}

// Problem keeps the code of the problem that the answer is, unless another has started.
func (a *answer) Problem(code string) {
	if a.status == 0 {
		a.code = code
	}
}

// WriteHeader starts the answer, unless the status only informs. A switch of protocols is
// the last status of an HTTP answer.
func (a *answer) WriteHeader(status int) {
	if status >= http.StatusOK || status == http.StatusSwitchingProtocols {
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

// Hijack hands the connection to a handler that switches its protocol.
func (a *answer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffered, err := http.NewResponseController(a.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("take over the connection: %w", err)
	}

	a.start(http.StatusSwitchingProtocols)

	return conn, buffered, nil
}

// Unwrap lets http.ResponseController reach net/http's writer.
func (a *answer) Unwrap() http.ResponseWriter { return a.ResponseWriter }

// start notes the status of an answer that starts.
func (a *answer) start(status int) {
	if a.status == 0 {
		a.status = status
	}
}
