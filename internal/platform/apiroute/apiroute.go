// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apiroute does before a route of a generated server what the generated code
// doesn't: it refuses a caller that the server doesn't know, reads the body up to a limit
// and as strictly as the API's schemas say, and gives a slow route more time than the
// server's own limits. No error of it quotes the request.
package apiroute

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// MaxBody is the most bytes of a request's body.
const MaxBody = 64 << 10

var errBody = errors.New("the body isn't what the route takes")

var _ error = (*http.MaxBytesError)(nil) // Tells errortype how net/http uses it.

// Route is what one route needs before the generated code reads its request.
type Route struct {
	// Check refuses a request, or nil. It can replace the request's body.
	Check func(writer http.ResponseWriter, request *http.Request) error
	// Limit is how long the request's work can take, in place of the server's own limits,
	// and Answer the time that the answer gets after it. A Limit of zero leaves both.
	Limit, Answer time.Duration
}

// Mux takes the routes of a generated server, as its BaseRouter. Each answers only a
// caller that the server knows, and no cache may keep an answer.
type Mux struct {
	*http.ServeMux

	Problems problemdetails.Errors
	Routes   map[string]Route // By pattern.
}

// HandleFunc adds the route with the pattern, behind its checks.
func (m Mux) HandleFunc(pattern string, next func(http.ResponseWriter, *http.Request)) {
	route := m.Routes[pattern]

	m.ServeMux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")

		if _, known := httpserver.CallerFrom(request.Context()); !known {
			// Without this, net/http reads the body before it sends the answer.
			writer.Header().Set("Connection", "close")
			m.Problems.Request(writer, request, problemdetails.New(http.StatusForbidden,
				"NotAllowed", "this is served only on the server's Unix socket, to its own user"))

			return
		}

		if route.Check != nil {
			err := route.Check(writer, request)
			if err != nil {
				m.Problems.Request(writer, request, err)

				return
			}
		}

		if route.Limit == 0 {
			next(writer, request)

			return
		}

		// The server's limit is for short requests. The one for reading ends with the body.
		err := http.NewResponseController(writer).
			SetWriteDeadline(time.Now().Add(route.Limit + route.Answer))
		if err != nil {
			m.Problems.Response(writer, request, fmt.Errorf("extend request: %w", err))

			return
		}

		ctx, cancel := context.WithTimeout(request.Context(), route.Limit)
		defer cancel()

		next(writer, request.WithContext(ctx))
	})
}

// Invalid is the refusal of a request that isn't what its route takes. A field, if given,
// is the one to blame.
func Invalid(field ...string) error {
	const detail = "the request isn't valid"

	fields := make([]problemdetails.Field, 0, len(field))
	for _, name := range field {
		fields = append(fields, problemdetails.Field{Name: name, Detail: detail})
	}

	return problemdetails.New(http.StatusBadRequest, "InvalidRequest", detail, fields...)
}

// Body reads the body of a request whose query is empty or the given one, and puts it back
// for the generated code. Any other query could be a mistyped dry run, which must not
// create something.
func Body(writer http.ResponseWriter, request *http.Request, query string) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, MaxBody))
	if _, large := errors.AsType[*http.MaxBytesError](err); large {
		return nil, problemdetails.New(http.StatusRequestEntityTooLarge, "RequestTooLarge",
			"the request is too large")
	}

	if err != nil || request.URL.RawQuery != "" && request.URL.RawQuery != query {
		return nil, Invalid()
	}

	request.Body, request.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))

	return raw, nil
}

// Object decodes data, which is one JSON object, into value. It refuses a member that
// value's type doesn't have or that data has twice, a null one, a missing one of required,
// bytes that aren't UTF-8, half of a surrogate pair, and anything after the object. Its
// error holds nothing of data, because the text of a decoder can quote it.
func Object[T any](data []byte, value *T, required ...string) error {
	var members map[string]jsontext.Value

	err := json.Unmarshal(data, &members)
	if err != nil || members == nil {
		return errBody
	}

	for _, name := range required {
		if _, found := members[name]; !found {
			return errBody
		}
	}

	for _, member := range members {
		if member.Kind() == jsontext.KindNull {
			return errBody
		}
	}

	err = json.Unmarshal(data, value, json.RejectUnknownMembers(true))
	if err != nil {
		return errBody
	}

	return nil
}
