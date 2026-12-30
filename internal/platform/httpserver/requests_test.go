// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"pgregory.net/rapid"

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
	get := func() int {
		answer := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		requests.Count(http.HandlerFunc(work)).ServeHTTP(answer, request)

		return answer.Code
	}

	first, _ := requests.Begin()

	requests.Drain(stop)

	// New work can begin until nothing is active.
	second, began := requests.Begin()

	first()
	first()

	if !began || stops != 0 || requests.Running() != 1 || get() != http.StatusNoContent {
		t.Errorf("busy: %d stops, %d running", stops, requests.Running())
	}

	second()
	requests.Drain(stop)

	if code := get(); stops != 1 || code != http.StatusServiceUnavailable {
		t.Errorf("quiet: %d stops, answer %d", stops, code)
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
				stopped := stops.Load() > 0
				report := requests.AdmitReport()
				end, ok := requests.Begin()

				if (report && stopped) || (ok && stops.Load() > 0) {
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

// Reports overlap until the whole sequence ends. Only ordinary requests
// should keep admission open once the server starts to drain.
func TestReportAdmission(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		work := rapid.SliceOf(rapid.SampledFrom([]string{"begin", "end", "report"}))
		events := work.Draw(run, "work")
		drain := rapid.IntRange(0, len(events)).Draw(run, "drain")
		rapid.SyncTest(run, func(run *rapid.T) { checkAdmission(run, events, drain) })
	})
}

func checkAdmission(run *rapid.T, work []string, drain int) {
	var (
		requests httpapi.Requests
		active   []func()
		stopped  bool
	)

	release := make(chan struct{})
	defer close(release)

	for index, event := range append(work, "report") {
		if index == drain {
			requests.Drain(func() { stopped = true })
		}

		if event == "end" && len(active) > 0 {
			active[0]()
			active = active[1:]
		}

		open := index < drain || len(active) > 0
		if event == "begin" && open {
			end, _ := requests.Begin()
			active = append(active, end)
		}

		var admitted bool

		go func() {
			admitted = requests.AdmitReport()

			<-release
		}()

		synctest.Wait()

		checkStep(run, &requests, open, admitted, stopped, len(active))
	}

	for _, end := range active {
		end()
	}

	checkStep(run, &requests, false, requests.AdmitReport(), stopped, 0)
}

func checkStep(run *rapid.T, requests *httpapi.Requests, open, admitted, stopped bool, active int) {
	end, began := requests.Begin()
	end()

	if began != open || admitted != open || requests.Running() != active || stopped == open {
		run.Fatalf("work %t, report %t, running %d, stopped %t, want open %t with %d active",
			began, admitted, requests.Running(), stopped, open, active)
	}
}
