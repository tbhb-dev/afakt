// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/health"
)

// stoppable runs a server of handler on listener that ends with stop, once somebody
// calls end.
func stoppable(
	t *testing.T, listener net.Listener, stop *health.Stop, handler http.HandlerFunc,
) (context.CancelFunc, <-chan error) {
	t.Helper()

	ctx, end := context.WithCancel(t.Context())
	done := make(chan error, 1)
	server := health.Server(stop.Count(handler))

	go func() {
		done <- stop.Run(ctx, slog.New(slog.DiscardHandler), listener, server, "listening")
	}()

	return end, done
}

// get asks for path, and returns once the answer has started. The function that it returns
// reads the rest.
func get(t *testing.T, listener net.Listener, path string) func() (int, string, error) {
	t.Helper()

	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"http://"+listener.Addr().String()+path, nil)
	response, err := http.DefaultClient.Do(request)

	if err == nil && response != nil {
		t.Cleanup(func() { _ = response.Body.Close() })
	}

	return func() (int, string, error) {
		if err != nil || response == nil {
			return 0, "", errors.Join(err)
		}

		body, err := io.ReadAll(response.Body)

		return response.StatusCode, string(body), err
	}
}

// partly starts its answer, ends it once release closes, and on /long only with its context.
func partly(release <-chan struct{}) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, "part")
		_ = http.NewResponseController(writer).Flush()

		if request.URL.Path == "/long" {
			<-request.Context().Done()

			return // It looks like a whole answer, so the connection has to be gone.
		}

		<-release
	}
}

// Checks steady-traffic of docs/src/requirements/server/stop-on-request.yaml: the server
// ends within the limit, and each request that a handler took gets its answer.
func TestStopUnderSteadyTraffic(t *testing.T) {
	t.Parallel()

	var taken, answered atomic.Int64

	busy, listener := make(chan struct{}), listen(t)
	end, ended := stoppable(t, listener, health.NewStop(health.StopLimit),
		func(writer http.ResponseWriter, _ *http.Request) {
			count := taken.Add(1)
			if count == 100 {
				close(busy)
			}

			<-time.After(time.Duration(count%7+2) * time.Millisecond) // Never in step.

			_, _ = io.WriteString(writer, "done")
		})

	var clients sync.WaitGroup
	for range 16 {
		clients.Go(func() {
			for { // Until the server refuses, or is gone.
				status, body, err := get(t, listener, "/")()
				if err != nil || status != http.StatusOK || body != "done" {
					return
				}

				answered.Add(1)
			}
		})
	}

	<-busy

	began := time.Now()

	end()

	err := <-ended
	if waited := time.Since(began); err != nil || waited > health.StopLimit/3 {
		t.Errorf("ended after %s: %v", waited, err)
	}

	clients.Wait()

	if taken.Load() != answered.Load() {
		t.Errorf("took %d requests, and answered %d", taken.Load(), answered.Load())
	}
}

// Checks new-request of docs/src/requirements/server/stop-on-request.yaml. Before that, a
// listener that failed on its own didn't make the others refuse.
func TestStopRefusesNewRequest(t *testing.T) {
	t.Parallel()

	release, stop, listener := make(chan struct{}), health.NewStop(time.Minute), listen(t)
	failed := listen(t)
	_ = failed.Close()
	lost := stop.Run(t.Context(), slog.New(slog.DiscardHandler), failed,
		health.Server(http.NotFoundHandler()), "listening")

	end, ended := stoppable(t, listener, stop, partly(release))
	running := get(t, listener, "/")
	unused := dial(t, listener)

	end()
	<-stop.Asked()

	status, body, err := get(t, listener, "/")()
	if err != nil || status != http.StatusServiceUnavailable {
		t.Errorf("a new request: %d %q, %v", status, body, err)
	}

	close(release)

	status, body, err = running()
	if err != nil || status != http.StatusOK || body != "part" {
		t.Errorf("the running request: %d %q, %v", status, body, err)
	}

	err = <-ended
	if err != nil || lost == nil {
		t.Errorf("ended with %v, and the closed listener with %v", err, lost)
	}

	closed(t, unused)
}

// Checks long-request of docs/src/requirements/server/stop-on-request.yaml, with a limit
// of 1 second for the 30.
func TestStopAtLimit(t *testing.T) {
	t.Parallel()

	release, stop, listener := make(chan struct{}), health.NewStop(time.Second), listen(t)
	end, ended := stoppable(t, listener, stop, partly(release))
	long, short := get(t, listener, "/long"), get(t, listener, "/")
	began := time.Now()

	end()
	<-stop.Asked()
	close(release)

	_, body, err := short()
	if err != nil || body != "part" {
		t.Errorf("the second request: %q, %v", body, err)
	}

	_, body, err = long()
	if waited := time.Since(began); err == nil || waited < time.Second {
		t.Errorf("the long request: %q after %s, %v", body, waited, err)
	}

	err = <-ended
	if d := time.Since(began); !errors.Is(err, context.DeadlineExceeded) || d > 6*time.Second {
		t.Errorf("ended after %s: %v", d, err)
	}
}
