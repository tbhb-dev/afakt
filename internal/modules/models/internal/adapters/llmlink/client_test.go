// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

// link is a fake of the proxy's link to the server.
type link func(*http.Request) (*http.Response, error)

func (l link) RoundTrip(request *http.Request) (*http.Response, error) { return l(request) }

func answer(body io.Reader) *http.Response {
	response := new(http.Response)
	response.StatusCode, response.Body = http.StatusAccepted, io.NopCloser(body)
	response.Header = http.Header{"Content-Encoding": {"gzip"}}

	return response
}

// outcome is what a request came to: the answer, the client's log and reports, and the error.
type outcome struct {
	got, logs string
	reports   int
	err       error
}

// send sends message over server.
func send(ctx context.Context, server link, message io.Reader) outcome {
	var (
		logged bytes.Buffer
		made   outcome
	)

	client := llmlink.New(server, slog.New(slog.NewTextHandler(&logged, nil)),
		func(context.Context) { made.reports++ })

	response, body, err := client.Send(ctx, "llm.afakt.internal", message)
	if err == nil && body != nil {
		var data []byte

		data, err = io.ReadAll(body)
		made.got = fmt.Sprintf("%d %s %s", response.Status,
			http.Header(response.Header).Get("Content-Encoding"), data)
		_ = body.Close()
	}

	made.logs, made.err = logged.String(), err

	return made
}

// A request has the route for model requests and these two headers, whatever the message says: it names no workload, no
// profile, and no token. The answer comes back as it is.
func TestSend(t *testing.T) {
	t.Parallel()

	const message = "GET /v1/agent-launches/launch/repository HTTP/1.1\r\n" +
		"Host: llm.afakt.internal\r\nAfakt-Profile: claude-code:other\r\n\r\n"

	server := link(func(request *http.Request) (*http.Response, error) {
		sent, err := io.ReadAll(request.Body)
		got := fmt.Sprintf("%s %s %v %s", request.Method, request.URL.Path, request.Header, sent)

		return answer(strings.NewReader(got)), err
	})

	made := send(t.Context(), server, strings.NewReader(message))

	const want = "202 gzip POST /v1/llm/requests map[Content-Type:[message/http] " +
		"X-Forwarded-Host:[llm.afakt.internal]] " + message
	if made.err != nil || made.got != want || made.logs != "" || made.reports != 0 {
		t.Errorf("got %+v", made)
	}
}

var errBroke = errors.New("it broke")

// What the link says about a request that got no answer decides what the proxy tells the agent.
func TestNoAnswer(t *testing.T) {
	t.Parallel()

	away := fmt.Errorf("%w: %w", serverlink.ErrUnavailable, errBroke)
	hung := fmt.Errorf("%w: %w: %w", serverlink.ErrUnavailable, serverlink.ErrSilent, errBroke)
	gone, silent := models.ErrModelServerUnreachable, models.ErrModelServerHung
	whole := func() io.Reader { return strings.NewReader("m") }
	broken := func() io.Reader { return iotest.ErrReader(errBroke) }
	closed := func() io.Reader { return iotest.ErrReader(io.ErrClosedPipe) }

	for _, test := range []struct {
		name         string
		left         bool // The agent hung up.
		message      func() io.Reader
		failed, want error
		logs, hung   int
	}{
		{"away", false, whole, away, gone, 1, 0},
		{"hung", false, whole, hung, silent, 0, 1},
		{"the agent left", true, whole, away, context.Canceled, 0, 0},
		{"a broken message", false, broken, away, serverlink.ErrUnavailable, 0, 0},
		{"a closed message", false, closed, away, gone, 1, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server := link(func(request *http.Request) (*http.Response, error) {
				_, _ = io.Copy(io.Discard, request.Body)

				return nil, test.failed
			})

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if test.left {
				cancel()
			}

			made := send(ctx, server, test.message())

			// Only an unreachable server is said to be one.
			if !errors.Is(made.err, test.want) ||
				errors.Is(made.err, gone) != errors.Is(test.want, gone) ||
				strings.Count(made.logs, "don't reach the server") != test.logs ||
				made.reports != test.hung {
				t.Errorf("got %+v", made)
			}
		})
	}
}

// The same reason again isn't logged, until a request has reached the server.
func TestLoggedOnce(t *testing.T) {
	t.Parallel()

	var (
		logged bytes.Buffer
		failed error
	)

	client := llmlink.New(link(func(*http.Request) (*http.Response, error) {
		if failed != nil {
			return nil, failed
		}

		return answer(strings.NewReader("")), nil
	}), slog.New(slog.NewTextHandler(&logged, nil)), func(context.Context) {})

	away := fmt.Errorf("%w: %w", serverlink.ErrUnavailable, errBroke)
	for _, failed = range []error{away, away, nil, away} {
		_, body, err := client.Send(t.Context(), "llm.afakt.internal", strings.NewReader("m"))
		if err == nil && body != nil {
			_ = body.Close()
		}
	}

	if count := strings.Count(logged.String(), "don't reach the server"); count != 2 {
		t.Errorf("%d lines in %q", count, &logged)
	}
}

// An answer whose server stops answering ends with that, and is reported once, unless the request had ended anyway.
func TestSilentAnswer(t *testing.T) {
	t.Parallel()

	for _, canceled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		reports := 0
		client := llmlink.New(link(func(*http.Request) (*http.Response, error) {
			return answer(iotest.ErrReader(serverlink.ErrSilent)), nil
		}), slog.New(slog.DiscardHandler), func(context.Context) { reports++ })

		_, body, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader("m"))
		if err != nil || body == nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		if canceled {
			cancel()
		}

		want, wantReports := models.ErrModelServerHung, 1
		if canceled {
			want, wantReports = context.Canceled, 0
		}

		for range 2 {
			_, err = body.Read(make([]byte, 1))
			if !errors.Is(err, want) {
				t.Errorf("canceled %t: %v", canceled, err)
			}
		}

		if reports != wantReports {
			t.Errorf("canceled %t: %d reports", canceled, reports)
		}

		_ = body.Close()
	}
}
