// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/domain/event"
)

func publishes(context.Context, event.External) error { return nil }

func serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

// forged is a webhook with a signature that no key made.
func forged(t *testing.T, body string) *http.Request {
	t.Helper()

	req := request(t, body)
	req.Header.Set("X-Hub-Signature-256", "sha256=sneaky")

	return req
}

// lines returns the log lines in logs without their times, and empties it.
func lines(logs *bytes.Buffer) []string {
	var found []string

	for line := range strings.Lines(logs.String()) {
		_, said, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		found = append(found, said)
	}

	logs.Reset()

	return found
}

// refusedLine is the log line about refused webhooks.
func refusedLine(unauthorized, tooLarge, wrongForm, unavailable int, field string) string {
	line := fmt.Sprintf(`level=WARN msg="refused webhooks" 401=%d 413=%d 422=%d 503=%d`,
		unauthorized, tooLarge, wrongForm, unavailable)
	if field != "" {
		line += " field=" + field
	}

	return line
}

// What an event takes from a body doesn't change when later requests use the same buffers.
func TestEventOutlivesItsBody(t *testing.T) {
	t.Parallel()

	var (
		first event.External
		said  []string
	)

	handler := webhook.GitHub(slog.New(slog.DiscardHandler), keyOf(key),
		func(_ context.Context, got event.External) error {
			if len(said) == 0 {
				first = got
			}

			said = append(said, fmt.Sprint(got))

			return nil
		})
	other := strings.NewReplacer(`:42`, `:97`, `1296269`, `7777777`, commit, commit[20:]+commit[:20])

	serve(handler, request(t, payload))

	for range 10 {
		serve(handler, request(t, other.Replace(payload)))
	}

	if len(said) != 11 || fmt.Sprint(first) != said[0] {
		t.Errorf("events %q, and the first is now %v", said, first)
	}
}

func TestTenPlaces(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var (
			logs    bytes.Buffer
			waiting sync.WaitGroup
		)

		release := make(chan struct{})
		handler := webhook.GitHub(slog.New(slog.NewTextHandler(&logs, nil)), keyOf(key),
			func(context.Context, event.External) error {
				<-release

				return nil
			})
		wait := func() {
			req := request(t, payload)

			waiting.Go(func() {
				if rec := serve(handler, req); rec.Code != http.StatusAccepted {
					t.Error("a webhook with a place gets", rec.Code)
				}
			})
			synctest.Wait()
		}

		for range 10 {
			wait()
		}

		eleventh := request(t, payload)
		eleventh.Body = io.NopCloser(unread{t})

		rec := serve(handler, eleventh)
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Connection") != "close" {
			t.Error("the eleventh webhook gets", rec.Code, rec.Header())
		}

		release <- struct{}{}

		synctest.Wait()
		wait() // The place that one webhook left.
		close(release)
		waiting.Wait()

		if got := lines(&logs); len(got) != 1 || got[0] != refusedLine(0, 0, 0, 1, "") {
			t.Error("log", got)
		}
	})
}

// A body takes memory once: each place keeps its buffer for the next request.
//
//nolint:paralleltest // It counts the allocations of the whole process.
func TestBodiesReuseMemory(t *testing.T) {
	body := strings.Repeat(" ", 5<<20)
	handler := webhook.GitHub(slog.New(slog.DiscardHandler), keyOf(key), nil)

	var requests [11]*http.Request
	for i := range requests {
		requests[i] = forged(t, body)
	}

	for index, req := range requests {
		var before, after runtime.MemStats

		runtime.ReadMemStats(&before)

		rec := serve(handler, req)

		runtime.ReadMemStats(&after)

		allocated := after.TotalAlloc - before.TotalAlloc
		if rec.Code != http.StatusUnauthorized ||
			index == 0 && allocated >= 8<<20 || index == 10 && allocated >= 1<<20 {
			t.Errorf("request %d gets %d and allocates %d bytes", index+1, rec.Code, allocated)
		}
	}
}

func TestSignedRate(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer

		calls := 0
		handler := webhook.GitHub(slog.New(slog.NewTextHandler(&logs, nil)), keyOf(key),
			func(context.Context, event.External) error {
				calls++

				return nil
			})
		status := func(req *http.Request) int { return serve(handler, req).Code }

		for range 200 {
			status(forged(t, payload))
		}

		// No time has passed, so forged webhooks would have used up the rate.
		for i := range 100 {
			if got := status(request(t, payload)); got != http.StatusAccepted {
				t.Fatal("after forged webhooks, signed webhook", i+1, "gets", got)
			}
		}

		above := status(request(t, payload))
		if above != http.StatusServiceUnavailable || calls != 100 {
			t.Error("above the rate:", above, "with", calls, "events")
		}

		time.Sleep(10 * time.Millisecond)

		if got := status(request(t, payload)); got != http.StatusAccepted {
			t.Error("a moment later:", got)
		}

		time.Sleep(time.Minute)
		status(forged(t, payload))

		want := []string{refusedLine(1, 0, 0, 0, ""), refusedLine(200, 0, 0, 1, "")}
		if got := lines(&logs); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Error("log", got)
		}
	})
}

// refusalCase is a refused request, its status, and the two lines that such requests make.
type refusalCase struct {
	build       func(*testing.T, string) *http.Request
	body        string
	status      int
	first, next string
}

// check refuses the request a thousand times within a minute, and once more after one.
func (c refusalCase) check(t *testing.T) {
	t.Helper()

	var logs bytes.Buffer

	handler := webhook.GitHub(slog.New(slog.NewTextHandler(&logs, nil)), keyOf(key), nil)
	refuse := func(times int) []string {
		for range times {
			if got := serve(handler, c.build(t, c.body)).Code; got != c.status {
				t.Fatal("status", got)
			}

			time.Sleep(10 * time.Millisecond) // Within the rate of signed webhooks.
		}

		return lines(&logs)
	}

	if got := refuse(1000); len(got) != 1 || got[0] != c.first {
		t.Error("within a minute:", got)
	}

	time.Sleep(time.Minute)

	if got := refuse(1); len(got) != 1 || got[0] != c.next {
		t.Error("after a minute:", got)
	}
}

// A thousand refusals make one line, and the next one a minute later has their count.
func TestRefusalsShareALine(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]refusalCase{
		"signature": {
			forged, "sneaky", http.StatusUnauthorized,
			refusedLine(1, 0, 0, 0, ""), refusedLine(1000, 0, 0, 0, ""),
		},
		"form": {
			request, with(`:42`, `:"sneaky"`), http.StatusUnprocessableEntity,
			refusedLine(0, 0, 1, 0, "number"), refusedLine(0, 0, 1000, 0, "number"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test.check)
		})
	}
}

// Refusals at the same time are each counted once.
func TestRefusalsAtTheSameTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var (
			logs    bytes.Buffer
			waiting sync.WaitGroup
		)

		handler := webhook.GitHub(slog.New(slog.NewTextHandler(&logs, nil)), keyOf(""), nil)

		for range 100 {
			req := request(t, payload)

			waiting.Go(func() { serve(handler, req) })
		}

		waiting.Wait()
		time.Sleep(time.Minute)
		serve(handler, request(t, payload))

		want := []string{refusedLine(1, 0, 0, 0, ""), refusedLine(100, 0, 0, 0, "")}
		if got := lines(&logs); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Error("log", got)
		}
	})
}

// Every sequence of six refusals and pauses of 30 seconds logs what a simple count says:
// a line at once, and then each refusal in the next line, a minute later at the earliest.
func TestRefusalSequences(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		fields := []string{"number", "repository.id"}
		bodies := []string{with(`:42`, `:"sneaky"`), with(`1296269`, `"sneaky"`)}

		for sequence := range 1 << 12 { // Four steps, six times.
			handler := webhook.GitHub(log, keyOf(key), nil)

			var (
				unsigned, wrong int
				field           string
				logged          time.Time
				want            []string
			)

			for steps, rest := 0, sequence; steps < 6; steps, rest = steps+1, rest/4 {
				switch step := rest % 4; step {
				case 3:
					time.Sleep(30 * time.Second)

					continue
				case 2:
					serve(handler, forged(t, "sneaky"))

					unsigned++
				default:
					serve(handler, request(t, bodies[step]))

					wrong, field = wrong+1, fields[step]
				}

				if time.Since(logged) >= time.Minute {
					want = append(want, refusedLine(unsigned, 0, wrong, 0, field))
					unsigned, wrong, field, logged = 0, 0, "", time.Now()
				}
			}

			if got := lines(&logs); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatal("sequence", sequence, "logs", got, "want", want)
			}
		}
	})
}
