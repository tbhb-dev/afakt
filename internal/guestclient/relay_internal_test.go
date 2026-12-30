// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Safety: the calls on the connections of the guest's programs aren't relayed, also once the client knows them.
func TestRelayKeepsItsOwnCalls(t *testing.T) {
	t.Parallel()

	session := new(Session)
	session.sends = newTransport(session)

	for _, pattern := range []string{"GET /v1/connections", "DELETE /v1/connections/{id}"} {
		session.sends.mux.Handle(pattern, http.NotFoundHandler())
		session.sends.routes[pattern] = route{
			limit: briefLimit,
			shape: nothing,
			check: nil,
			id:    nil,
		}
	}

	for method, path := range map[string]string{
		http.MethodGet:    "/v1/connections",
		http.MethodDelete: "/v1/connections/c1",
	} {
		recorder := httptest.NewRecorder()
		// Without the refusal, the relay would send on a connection that isn't there, and panic.
		session.Relay().
			ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), method, path, nil))

		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d", method, path, recorder.Code)
		}
	}
}
