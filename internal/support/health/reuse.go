// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health

import (
	"context"
	"net/http"
	"sync"
	"time"
)

const (
	reuse = time.Second // How long an answer of Reused counts.
	// Less than the Timeout of a listener, so that the answer still goes out.
	runLimit = 3 * time.Second
)

// run is one run of all checks.
type run struct {
	answered chan struct{} // Closed once states and at are set for good.
	returned chan struct{} // Closed once no check of the run is still running.
	states   map[string]bool
	at       time.Time
}

// verdict is what one check said.
type verdict struct {
	name   string
	passed bool
}

// spent says whether the next run can start: no check of this one is still running, and
// its answer is old.
func (r *run) spent() bool {
	select {
	case <-r.returned:
	default:
		return false
	}

	select {
	case <-r.answered:
		return time.Since(r.at) >= reuse
	default:
		return false
	}
}

// Reused reports each check like Health with the status 200, for a listener that anyone
// can ask without a limit. An answer counts for a second, and one run of the checks
// happens at a time. A run has three seconds in total and ends with service. A check that
// it cuts off, or that gets no turn, answers false. While a check that ignores its
// context is still running, the answer stays as it is, and no other run starts.
func (checks Checks) Reused(service context.Context) http.HandlerFunc {
	var (
		mutex sync.Mutex
		last  *run
	)

	return func(writer http.ResponseWriter, request *http.Request) {
		mutex.Lock()

		if last == nil || last.spent() {
			// The run belongs to every request, so it doesn't end with this one.
			last = checks.start(service)
		}

		current := last

		mutex.Unlock()

		select {
		case <-current.answered:
			writer.Header().Set("Content-Type", "application/json")
			writeStates(writer, current.states)
		case <-request.Context().Done():
		}
	}
}

// start runs the checks, one after another, beside the caller.
func (checks Checks) start(service context.Context) *run {
	ctx, cancel := context.WithTimeout(service, runLimit)
	current := &run{
		answered: make(chan struct{}), returned: make(chan struct{}),
		states: make(map[string]bool, len(checks)), at: time.Time{},
	}

	for name := range checks {
		current.states[name] = false
	}

	// It has room for all, so that a check that returns too late doesn't block.
	verdicts := make(chan verdict, len(checks))

	go func() {
		defer close(current.returned)
		defer close(verdicts)

		for name, check := range checks {
			if ctx.Err() != nil {
				return
			}

			one, stop := context.WithTimeout(ctx, time.Second)
			passed := check(one)

			stop()

			verdicts <- verdict{name, passed && ctx.Err() == nil}
		}
	}()

	go func() {
		defer cancel()

		current.collect(ctx, verdicts)
	}()

	return current
}

// collect takes the verdicts until the run is over or out of time, and then answers.
func (r *run) collect(ctx context.Context, verdicts <-chan verdict) {
	defer func() {
		r.at = time.Now()
		close(r.answered)
	}()

	for {
		select {
		case said, more := <-verdicts:
			if !more {
				return
			}

			r.states[said.name] = said.passed
		case <-ctx.Done():
			return
		}
	}
}
