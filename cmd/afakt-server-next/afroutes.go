// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	afOutputRoute = "GET /api/v1/workloads/{id}/instances/{instance}/output/{stream}"
	afPatchRoute  = "GET /api/v1/agent-launches/{id}/patch"
)

var errUnregisteredRoute = errors.New("the af API allows a route that the socket doesn't have")

func afWorkloadRoutes() []string {
	return []string{
		"POST /api/v1/agent-launch-requests",
		"GET /api/v1/agent-launches/{id}/result",
		afPatchRoute,
		"GET /api/v1/workloads",
		"POST /api/v1/workloads",
		"GET /api/v1/workloads/{id}",
		"GET /api/v1/workloads/{id}/instances/{instance}",
		"POST /api/v1/workloads/{id}/instances/{instance}/stop",
		"POST /api/v1/workloads/inputs",
		afOutputRoute,
	}
}

// mountAFWorkloadRoutes adds the named handlers from the socket to the af API. The
// af mux fills path values and its server supplies the proved caller.
func mountAFWorkloadRoutes(
	api *remoteAPI, socket *http.ServeMux, limits map[string]int64,
) error {
	if api == nil {
		return nil
	}

	for _, route := range afWorkloadRoutes() {
		method, path, _ := strings.Cut(route, " ")
		probe := new(http.Request)
		probe.Method, probe.URL = method, new(url.URL)
		probe.URL.Path = path

		handler, found := socket.Handler(probe)
		if found != route {
			return fmt.Errorf("%w: %s", errUnregisteredRoute, route)
		}

		if route == afOutputRoute || route == afPatchRoute {
			handler = whileAFRequest(handler)
		}

		api.mux.Handle(route, handler)
		api.limits[route] = cmp.Or(limits[route], remoteAPIBody)
	}

	api.streams = append(api.streams, afOutputRoute)

	return nil
}

// whileAFRequest interrupts a blocked write as soon as the certified request ends.
// The caller has already entered the request and bounded its context.
func whileAFRequest(next http.Handler) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ended := make(chan struct{})
		stop := context.AfterFunc(request.Context(), func() {
			_ = http.NewResponseController(writer).SetWriteDeadline(time.Now())

			close(ended)
		})

		defer func() {
			if !stop() {
				<-ended
			}
		}()

		next.ServeHTTP(writer, request)
	}
}
