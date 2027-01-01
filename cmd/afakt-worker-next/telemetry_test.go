// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	"go.tbhb.dev/afakt/internal/platform/testutil/otlptest"
)

// shared is a buffer that the program writes and the test reads.
type shared struct {
	sync.Mutex

	text bytes.Buffer
}

func (s *shared) Write(p []byte) (int, error) {
	s.Lock()
	defer s.Unlock()

	n, _ := s.text.Write(p) // A buffer takes all.

	return n, nil
}

func (s *shared) String() string {
	s.Lock()
	defer s.Unlock()

	return s.text.String()
}

// runWorker runs the worker with address as its collector until use returns, and gives its exit status.
func runWorker(t *testing.T, address string, use func(stderr *shared)) (int, string) {
	t.Helper()

	var stderr shared

	dir := workloadstest.Folder(t)
	proc := newTestProcess(
		[]string{"--data-dir=" + dir, "--link-socket=" + dir + "/l", testHealthFlag},
		map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": address},
		io.Discard,
		&stderr,
		"v1.2.3",
	)
	opts := runtimeOptions{token: fakeToken(false), stopLimit: moduleStopLimit}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan int, 1)

	go func() { done <- runWith(ctx, proc, moduleSet{register: nil}, opts) }()

	use(&stderr)
	cancel()

	return <-done, stderr.String()
}

// get asks the health listener of a worker that listens, and returns the answer's trace ID.
func get(t *testing.T, stderr *shared) string {
	t.Helper()

	listening(t, stderr)

	var address string

	for line := range strings.Lines(stderr.String()) {
		var entry struct{ Msg, Address string }
		if json.Unmarshal([]byte(line), &entry) == nil && entry.Msg == "listening" {
			address = entry.Address
		}
	}

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"http://"+address+"/nowhere", nil)
	if err != nil || request == nil {
		t.Fatal(err)

		return ""
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return ""
	}

	_ = response.Body.Close()

	return response.Header.Get(telemetry.TraceHeader)
}

// listening waits until the worker has logged that it listens.
func listening(t *testing.T, stderr *shared) {
	t.Helper()

	for end := time.Now().Add(time.Minute); !strings.Contains(stderr.String(), "listening"); {
		if time.Now().After(end) {
			t.Fatalf("the worker doesn't listen: %s", stderr.String())
		}

		time.Sleep(time.Millisecond)
	}
}

// The collector gets the worker's log records, and one request's completion record and span
// under one trace ID.
func TestWorkerSendsTelemetry(t *testing.T) {
	t.Parallel()

	collector := otlptest.Start(t)

	var traceID string

	status, stderr := runWorker(t, collector.URL, func(stderr *shared) {
		resource, _ := collector.LogRecord(t, "listening")
		if resource["service.name"] != programName ||
			resource["deployment.environment.name"] == "" {
			t.Errorf("the log's resource is %q", resource)
		}

		traceID = get(t, stderr)

		_, ended := collector.LogRecord(t, "request ended")
		if ended["trace_id"] != traceID {
			t.Errorf("the completion record of %s has %q", traceID, ended)
		}
	})
	if status != 0 || strings.Contains(stderr, `"level":"WARN"`) {
		t.Errorf("status %d with %s", status, stderr)
	}

	// The stop sends what's left.
	if name := collector.Span(t, traceID); name != "unmatched" {
		t.Errorf("the span is %q", name)
	}
}

// A collector that doesn't work changes nothing but one line.
func TestWorkerWithBrokenCollector(t *testing.T) {
	t.Parallel()

	for name, address := range otlptest.Broken(t) {
		status, stderr := runWorker(t, address, func(stderr *shared) { listening(t, stderr) })
		if status != 0 || strings.Count(stderr, "OTEL_EXPORTER_OTLP_ENDPOINT") != 1 {
			t.Errorf("%s: status %d with %s", name, status, stderr)
		}
	}
}
