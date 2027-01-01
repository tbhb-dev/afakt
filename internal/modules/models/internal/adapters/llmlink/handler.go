// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

const (
	route = "/v1/llm/requests"

	contentTypeHeader = "Content-Type"
	messageType       = "message/http"
	hostHeader        = "X-Forwarded-Host"
	workloadHeader    = "Afakt-Workload-Id"
	profileHeader     = "Afakt-Profile"
)

var workloadPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Gateway answers a workload's model request through an LLM profile.
type Gateway interface {
	// Serve reads a request from message and answers writer. The profile is
	// unchecked. Neither reads nor writes have a time limit, and message has no
	// limit on its size, so Serve sets its own. It returns soon after ctx ends.
	Serve(ctx context.Context, writer http.ResponseWriter, message io.Reader,
		workloadID, profile string)
}

// Handle adds the route of model requests to mux, which gateway answers.
func Handle(mux *http.ServeMux, gateway Gateway) {
	mux.HandleFunc("POST "+route, handler(gateway))
}

func handler(gateway Gateway) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if !once(writer, request.Header, map[string]func(string) bool{
			workloadHeader: workloadPattern.MatchString,
			profileHeader:  func(string) bool { return true }, // The gateway checks it.
		}) {
			return
		}

		Serve(gateway, writer, request,
			request.Header.Get(workloadHeader), request.Header.Get(profileHeader))
	}
}

// Serve gives a model request to gateway for a workload and its LLM profile. The
// caller of Serve vouches for both, and Serve reads neither from the request.
func Serve(
	gateway Gateway, writer http.ResponseWriter, request *http.Request,
	workloadID, profile string,
) {
	// The gateway can wait minutes for a secret before it reads, and for the model
	// before it writes, so it sets its own limits. This is net/http's writer in the
	// handler's goroutine, so neither call can fail.
	control := http.NewResponseController(writer)
	_ = control.SetReadDeadline(time.Time{})
	_ = control.SetWriteDeadline(time.Time{})

	if !once(writer, request.Header, map[string]func(string) bool{
		contentTypeHeader: func(value string) bool { return value == messageType },
		hostHeader:        func(value string) bool { return value == egress.ModelName },
	}) {
		return
	}

	gateway.Serve(request.Context(), writer, request.Body, workloadID, profile)
}

// once says whether each of these headers is there once, with a valid value. It
// answers a request where one isn't.
func once(
	writer http.ResponseWriter, header http.Header, checks map[string]func(string) bool,
) bool {
	for name, valid := range checks {
		if values := header.Values(name); len(values) != 1 || !valid(values[0]) {
			http.Error(writer, name+" has to appear once, with a valid value",
				http.StatusBadRequest)

			return false
		}
	}

	return true
}
