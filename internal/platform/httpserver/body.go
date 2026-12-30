// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	// MaxBody is the most bytes that a body has, unless the options say otherwise.
	MaxBody = 1 << 20
	// NoLimit in Options.BodyLimits leaves the body to the handler, as it arrives.
	NoLimit = -1
)

var _ error = (*http.MaxBytesError)(nil) // Tells errortype how net/http uses it.

// limitBody reads the whole body before a handler runs, so that one over limit is refused
// although a decoder could stop before its end. writer is net/http's own, which then closes
// the connection.
func limitBody(writer http.ResponseWriter, request *http.Request, limit int64) error {
	tooLarge := problemdetails.New(http.StatusRequestEntityTooLarge, "request-too-large",
		"the request is too large")

	// Before it reads, so that a client that waits for "100 Continue" sends nothing.
	if request.ContentLength > limit {
		return tooLarge
	}

	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, limit))
	if _, large := errors.AsType[*http.MaxBytesError](err); large {
		return tooLarge
	}

	if err != nil {
		return problemdetails.New(http.StatusBadRequest, "invalid-request",
			"the request's body didn't arrive")
	}

	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))

	return nil
}
