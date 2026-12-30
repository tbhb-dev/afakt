// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package webroutes is what the handler of an API group registers its browser routes with.
// The module web implements it, so that no handler imports that module.
package webroutes

import "net/http"

// Registry takes the routes of the API that a browser can use.
type Registry interface {
	// Handle has handler answer pattern, which is a method and a path as api/ has it, such as
	// "GET /api/v1/workloads/{id}", where {id} stands for one segment. It returns an error
	// when the registry doesn't take the route.
	Handle(pattern string, handler http.Handler) error
}
