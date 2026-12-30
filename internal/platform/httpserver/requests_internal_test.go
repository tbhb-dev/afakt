// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDrain(t *testing.T) {
	t.Parallel()

	var requests Requests

	stops := 0
	stop := func() { stops++ }

	first, _ := requests.Begin()

	requests.Drain(stop)

	// New work can begin until nothing is active.
	second, began := requests.Begin()

	first()
	first()

	if !began || stops != 0 || requests.Running() != 1 {
		t.Errorf("busy: %d stops, %d running", stops, requests.Running())
	}

	second()
	requests.Drain(stop)

	if _, began = requests.Begin(); stops != 1 || began {
		t.Errorf("quiet: %d stops, began %t", stops, began)
	}

	var idle Requests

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
		requests Requests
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

// After Drain has closed admission, an uncounted route answers 200 and a counted one 503.
func TestUncountedAfterDrain(t *testing.T) {
	t.Parallel()

	requests := new(Requests)
	mux := routes(new(atomic.Int32), "GET /api/status", "GET /api/counted")

	server := start(t, mux, Options{
		Requests: requests, Uncounted: []string{"GET /api/status"},
	})

	requests.Drain(func() {})

	status := ask(t, "unix", server.socket, "GET /api/status", "")
	counted := ask(t, "unix", server.socket, "GET /api/counted", "")

	if status.status != http.StatusOK || counted.status != http.StatusServiceUnavailable {
		t.Errorf("after drain: uncounted %d %v, counted %d %v",
			status.status, status.err, counted.status, counted.err)
	}

	server.stop()
	requireOK(t, server.wait(t))
}
