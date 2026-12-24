// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
)

func TestDrain(t *testing.T) {
	t.Parallel()

	var requests httpapi.Requests

	stops := 0
	stop := func() { stops++ }
	work := func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}
	get := func() *httptest.ResponseRecorder {
		answer := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		requests.Count(http.HandlerFunc(work)).ServeHTTP(answer, request)

		return answer
	}

	first, _ := requests.Begin()

	requests.Drain(stop)

	// New work can begin until nothing is active.
	second, began := requests.Begin()

	first()
	first()

	if !began || stops != 0 || requests.Running() != 1 || get().Code != http.StatusNoContent {
		t.Errorf("busy: %d stops, %d running", stops, requests.Running())
	}

	second()
	requests.Drain(stop)

	answer := get()
	if stops != 1 || answer.Code != http.StatusServiceUnavailable ||
		!strings.Contains(answer.Body.String(), `"code":"server-stopping"`) {
		t.Errorf("quiet: %d stops, answer %d %s", stops, answer.Code, answer.Body)
	}

	var idle httpapi.Requests

	idle.Drain(stop)

	_, began = idle.Begin()
	if stops != 2 || began {
		t.Errorf("idle: %d stops, began %t", stops, began)
	}
}

// No work begins after the stop, however the calls interleave.
func TestDrainRace(t *testing.T) {
	t.Parallel()

	var (
		requests httpapi.Requests
		stops    atomic.Int32
		workers  sync.WaitGroup
	)

	for range 8 {
		workers.Go(func() {
			for range 1000 {
				end, ok := requests.Begin()
				if ok && stops.Load() > 0 {
					t.Error("work began after the stop")
				}

				end()
			}
		})
	}

	requests.Drain(func() { stops.Add(1) })
	workers.Wait()

	if stops.Load() != 1 || requests.Running() != 0 {
		t.Errorf("%d stops, %d running", stops.Load(), requests.Running())
	}
}
