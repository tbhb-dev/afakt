// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apiwire

import "net/http"

// Routes is a mux that takes only the patterns that Keep accepts. A generated
// server registers every operation of its group, and this leaves some out, which
// then answer like a route that doesn't exist.
type Routes struct {
	*http.ServeMux

	Keep func(pattern string) bool
}

// HandleFunc adds a route that Keep accepts.
func (r Routes) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	if r.Keep(pattern) {
		r.ServeMux.HandleFunc(pattern, handler)
	}
}
