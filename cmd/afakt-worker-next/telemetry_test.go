// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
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

		listening(t, stderr)

		// Without a worker, only the health listener has an address.
		address := regexp.MustCompile(`127\.0\.0\.1:[1-9][0-9]*`).FindString(stderr.String())
		traceID = otlptest.TraceID(t, http.DefaultClient, "http://"+address+"/nowhere")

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
