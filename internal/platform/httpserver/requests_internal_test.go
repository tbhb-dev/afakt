// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"pgregory.net/rapid"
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

	if !began || stops != 0 || requests.Running() != 1 || !requests.admit() {
		t.Errorf("busy: %d stops, %d running", stops, requests.Running())
	}

	second()
	requests.Drain(stop)

	if _, began = requests.Begin(); stops != 1 || began || requests.admit() {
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
				stopped := stops.Load() > 0
				admitted := requests.admit()
				end, ok := requests.Begin()

				if (admitted && stopped) || (ok && stops.Load() > 0) {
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

const endEvent = "end"

// Uncounted requests overlap until the whole sequence ends. Only counted ones should keep
// admission open once the program starts to drain.
func TestUncountedAdmission(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		work := rapid.SliceOf(rapid.SampledFrom([]string{"begin", endEvent, "admit"}))
		events := work.Draw(run, "work")
		drain := rapid.IntRange(0, len(events)).Draw(run, "drain")
		rapid.SyncTest(run, func(run *rapid.T) { checkAdmission(run, events, drain) })
	})
}

func checkAdmission(run *rapid.T, work []string, drain int) {
	var (
		requests Requests
		active   []func()
		stopped  bool
	)

	release := make(chan struct{})
	defer close(release)

	for index, event := range append(work, "admit") {
		if index == drain {
			requests.Drain(func() { stopped = true })
		}

		if event == endEvent && len(active) > 0 {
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
			admitted = requests.admit()

			<-release
		}()

		synctest.Wait()

		checkStep(run, &requests, open, admitted, stopped, len(active))
	}

	for _, end := range active {
		end()
	}

	checkStep(run, &requests, false, requests.admit(), stopped, 0)
}

func checkStep(run *rapid.T, requests *Requests, open, admitted, stopped bool, active int) {
	end, began := requests.Begin()
	end()

	if began != open || admitted != open || requests.Running() != active || stopped == open {
		run.Fatalf("work %t, admitted %t, running %d, stopped %t, want open %t with %d active",
			began, admitted, requests.Running(), stopped, open, active)
	}
}
