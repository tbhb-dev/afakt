// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload serves the workload supervisor API.
//
//nolint:godoclint // gen.go carries a generated package comment.
package workload

import (
	"fmt"
	"io"
	"log/slog"
)

// String formats the server response without revealing any token.
func (r GetStartCredentials200JSONResponse) String() string {
	return fmt.Sprintf("{Body:%s Headers:%+v}", r.Body.String(), r.Headers)
}

// GoString formats the server response as Go syntax without revealing any token.
func (r GetStartCredentials200JSONResponse) GoString() string {
	return fmt.Sprintf(
		"workload.GetStartCredentials200JSONResponse{Body:%s, Headers:%#v}",
		r.Body.GoString(),
		r.Headers,
	)
}

// Format writes the server response without revealing any token for every format verb.
func (r GetStartCredentials200JSONResponse) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, r.GoString())

		return
	}

	_, _ = io.WriteString(state, r.String())
}

// LogValue returns a structured log value without any token.
func (r GetStartCredentials200JSONResponse) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Any("body", r.Body.LogValue()),
		slog.String("cacheControl", r.Headers.CacheControl),
	)
}
