// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// stopsFake keeps the last stop that it got.
type stopsFake struct {
	stops []string
	grace time.Duration
	err   error
}

func (s *stopsFake) StopStart(
	_ context.Context, project, workloadID, start string, grace time.Duration,
) error {
	s.stops, s.grace = append(s.stops, project+" "+workloadID+" "+start), grace

	return s.err
}

// stopPoster sends a body and a query to the stop route as a caller.
func stopPoster(t *testing.T, stops *stopsFake) func(int, string, string) (int, string) {
	t.Helper()

	server := new(Server)
	server.Project, server.ReadWorkload = testProject, workloadFixture{"", nil}
	server.Stops = stops
	mux := http.NewServeMux()

	err := server.registerWorkloads(mux, slog.New(slog.DiscardHandler), 0)
	if err != nil {
		t.Fatal(err)
	}

	return func(caller int, query, body string) (int, string) {
		ctx := context.WithValue(t.Context(), callerKey{}, caller)
		recorder := httptest.NewRecorder()
		path := "/api/v1/workloads/" + parentID + "/starts/" + startID + "/stop" + query
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodPost, path,
			strings.NewReader(body)))

		return recorder.Code, recorder.Body.String()
	}
}

// A stop takes 10 seconds of grace without one, and at most 60. It answers with
// the start, and only its owner gets through.
func TestStopRoute(t *testing.T) {
	t.Parallel()

	stops := new(stopsFake)
	post := stopPoster(t, stops)

	for body, grace := range map[string]time.Duration{
		"": 10 * time.Second, "{}": 10 * time.Second,
		`{"termination_grace":"0s"}`: 0, `{"termination_grace":"60s"}`: time.Minute,
	} {
		code, answer := post(0, "", body)
		if code != http.StatusOK || !strings.Contains(answer, startID) || stops.grace != grace {
			t.Errorf("%q: got %d %s with %s", body, code, answer, stops.grace)
		}
	}

	accepted := len(stops.stops)

	for _, body := range []string{
		`{"termination_grace":"61s"}`, `{"termination_grace":"1m"}`, `{"termination_grace":10}`,
		`{"grace":"1s"}`, "[]", "{}" + strings.Repeat(" ", 1<<10),
	} {
		code, _ := post(0, "", body)
		if code != http.StatusBadRequest {
			t.Errorf("%.40q: got %d", body, code)
		}
	}

	query, _ := post(0, "?x=1", "")
	stranger, _ := post(1, "", "")

	if query != http.StatusBadRequest || stranger != http.StatusForbidden ||
		len(stops.stops) != accepted {
		t.Errorf("got %d and %d, and %d stops", query, stranger, len(stops.stops)-accepted)
	}
}
