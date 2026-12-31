// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/health"
)

// readyz returns what answers the probes of a program with these checks of readiness.
func readyz(service context.Context, t *testing.T, checks map[string]health.Check) http.Handler {
	t.Helper()

	list := new(health.Checklist)
	for name, check := range checks {
		list.Ready(name, check)
	}

	return handler(service, t, list)
}

// asked is one request and what became of it.
type asked struct {
	body  string
	after time.Duration
}

// ask sends one request now, and returns what gets its answer.
func ask(ctx context.Context, handler http.Handler) <-chan asked {
	done := make(chan asked, 1)
	start := time.Now()

	go func() {
		answer := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/readyz", nil)
		handler.ServeHTTP(answer, request)

		done <- asked{answer.Body.String(), time.Since(start)}
	}()

	return done
}

// Safety: one run at a time, for all requests of one second. A request that ends early
// doesn't end the run.
func TestReusedRunsOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32

		database := func(ctx context.Context) bool {
			runs.Add(1)
			time.Sleep(500 * time.Millisecond)

			return ctx.Err() == nil
		}
		handler := readyz(t.Context(), t, map[string]health.Check{"database": database})
		first, cancel := context.WithCancel(t.Context())
		gone := ask(first, handler)

		synctest.Wait()

		answers := make([]<-chan asked, 0, 100)

		for range 100 {
			answers = append(answers, ask(t.Context(), handler))
		}

		synctest.Wait()
		cancel()

		if got := <-gone; got.body != "" || got.after != 0 {
			t.Errorf("the canceled request: %+v", got)
		}

		for _, answer := range answers {
			if got := <-answer; got.body != `{"database":true}` {
				t.Fatalf("got %+v", got)
			}
		}

		time.Sleep(time.Second - time.Nanosecond)

		if got := <-ask(t.Context(), handler); got.after != 0 || runs.Load() != 1 {
			t.Errorf("within a second: %+v after %d runs", got, runs.Load())
		}

		time.Sleep(time.Nanosecond)
		<-ask(t.Context(), handler)

		if runs.Load() != 2 {
			t.Errorf("after a second: %d runs", runs.Load())
		}
	})
}

// A run has three seconds. A check that the limit cuts off, or that gets no turn, fails.
func TestReusedLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32

		slow := func(ctx context.Context) bool {
			runs.Add(1)

			select {
			case <-ctx.Done():
			case <-time.After(900 * time.Millisecond):
			}

			return true // Also when the limit cut it off.
		}
		checks := map[string]health.Check{
			"a": slow, "b": slow, "c": slow, "d": slow, "e": slow, "f": slow,
		}

		got := <-ask(t.Context(), readyz(t.Context(), t, checks))

		synctest.Wait()

		if got.after != 3*time.Second || strings.Count(got.body, "true") != 3 ||
			strings.Count(got.body, "false") != 3 || runs.Load() != 4 {
			t.Errorf("got %+v after %d checks", got, runs.Load())
		}
	})
}

// A check that ignores its context holds no request past the limit, and no second run
// starts beside it.
func TestReusedStuck(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32

		release := make(chan struct{})
		stuck := func(context.Context) bool {
			runs.Add(1)
			<-release

			return true
		}
		probes := readyz(t.Context(), t, map[string]health.Check{"stuck": stuck})

		for _, want := range []time.Duration{3 * time.Second, 0, 0} {
			got := <-ask(t.Context(), probes)
			if got.body != `{"stuck":false}` || got.after != want {
				t.Errorf("while stuck: %+v", got)
			}

			time.Sleep(time.Hour)
		}

		if runs.Load() != 1 {
			t.Errorf("%d runs beside each other", runs.Load())
		}

		close(release)
		synctest.Wait()

		if got := <-ask(t.Context(), probes); got.body != `{"stuck":true}` {
			t.Errorf("after the check returned: %+v", got)
		}
	})
}

// A run of the checks of readiness ends when the server stops, for a check that waits for its context and
// for one that ignores it.
func TestReusedStops(t *testing.T) {
	t.Parallel()

	for _, ignores := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			service, stop := context.WithCancel(t.Context())
			release := make(chan struct{})
			check := func(ctx context.Context) bool {
				if !ignores {
					<-ctx.Done()
				} else {
					<-release
				}

				return true
			}
			probes := readyz(service, t, map[string]health.Check{"a": check})
			answer := ask(t.Context(), probes)

			time.Sleep(time.Millisecond)
			stop()

			if got := <-answer; got.body != `{"a":false}` || got.after != time.Millisecond {
				t.Errorf("ignores %t: %+v", ignores, got)
			}

			close(release) // The bubble fails if a goroutine stays.
		})
	}
}

// model says when a request at now gets its answer, and whether it passes. Each run has
// one check, which ignores its context and takes a time of its own.
type model struct {
	runs               int
	answered, returned time.Time
	passed             bool
}

func (m *model) ask(now time.Time, takes time.Duration) {
	if m.runs == 0 || !now.Before(m.returned) && now.Sub(m.answered) >= time.Second {
		m.runs++
		m.returned, m.passed = now.Add(takes), takes < 3*time.Second
		m.answered = now.Add(min(takes, 3*time.Second))
	}
}

// replay sends a request after each gap, and returns where the handler and the model
// differ. The check of the handler's run number n takes takes[n].
func replay(t *testing.T, gaps, takes []time.Duration) []string {
	t.Helper()

	var (
		mutex sync.Mutex
		runs  int
		want  model
		group sync.WaitGroup
		wrong []string
	)

	differs := func(format string, values ...any) {
		mutex.Lock()
		defer mutex.Unlock()

		wrong = append(wrong, fmt.Sprintf(format, values...))
	}
	probes := readyz(t.Context(), t, map[string]health.Check{"a": func(context.Context) bool {
		mutex.Lock()
		own := takes[runs]
		runs++
		mutex.Unlock()
		time.Sleep(own)

		return true
	}})

	for _, gap := range gaps {
		time.Sleep(gap)
		synctest.Wait()
		want.ask(time.Now(), takes[min(want.runs, len(takes)-1)])

		answer, body := ask(t.Context(), probes), fmt.Sprintf(`{"a":%t}`, want.passed)
		wait := max(0, time.Until(want.answered))

		group.Go(func() {
			if got := <-answer; got.body != body || got.after != wait {
				differs("%+v, want %s after %s", got, body, wait)
			}
		})
	}

	group.Wait()
	time.Sleep(time.Minute) // Every check returns.
	synctest.Wait()

	mutex.Lock()
	gotRuns := runs
	mutex.Unlock()

	if gotRuns != want.runs {
		differs("%d runs, want %d", gotRuns, want.runs)
	}

	return wrong
}

// Every sequence of requests and check times gets the model's runs and answers.
func TestReusedModel(t *testing.T) {
	t.Parallel()

	times := func(values ...int) *rapid.Generator[time.Duration] {
		all := make([]time.Duration, len(values))
		for i, value := range values {
			all[i] = time.Duration(value) * time.Millisecond
		}

		return rapid.SampledFrom(all)
	}

	rapid.Check(t, func(draw *rapid.T) {
		gaps := rapid.SliceOfN(times(0, 1, 400, 999, 1000, 2500, 5000), 1, 12).Draw(draw, "gaps")
		takes := rapid.SliceOfN(times(0, 300, 2001, 4001, 9001), 12, 12).Draw(draw, "takes")

		var wrong []string

		synctest.Test(t, func(t *testing.T) { wrong = replay(t, gaps, takes) })

		if wrong != nil {
			draw.Fatal(wrong)
		}
	})
}
