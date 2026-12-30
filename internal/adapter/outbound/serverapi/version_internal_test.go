// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	asksCreate = "POST /api/v1/llm-profiles"
	asksStatus = "GET /api/v1/server"
)

// answered is a whole HTTP answer.
func answered(status int, body string) string {
	return fmt.Sprintf("HTTP/1.1 %d Text\r\nContent-Length: %d\r\n\r\n%s", status, len(body), body)
}

// running is a fake server in memory. It answers a request for its status with status,
// and any other with answer. An empty one stands for silence.
type running struct {
	answer, status           string
	answerAfter, statusAfter time.Duration
	asked                    []string
}

func (r *running) open(context.Context) (net.Conn, error) {
	near, far := net.Pipe()
	go r.serve(far)

	return near, nil
}

func (r *running) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return
	}

	asked := request.Method + " " + request.URL.Path
	r.asked = append(r.asked, asked)

	does, after := r.answer, r.answerAfter
	if asked == asksStatus {
		does, after = r.status, r.statusAfter
	}

	<-time.After(after)

	if does != hangsUp {
		_, _ = io.WriteString(conn, does)
		_, _ = io.Copy(io.Discard, conn) // Until the client closes the connection.
	}
}

// ask runs one command of a client with this version, and returns its error's code and
// text, and how long it took.
func (r *running) ask(
	t *testing.T, version string, command func(context.Context, *Client) error,
) (string, time.Duration) {
	t.Helper()

	client, start := New(version, nil), time.Now()
	client.open = r.open
	err := command(t.Context(), client)
	took := time.Since(start)

	synctest.Wait()

	if failure, ok := errors.AsType[*errs.CodeError](err); ok {
		return failure.Code + ": " + failure.Message, took
	}

	return fmt.Sprint(err), took
}

// build is a version by its number. 0 is a dev build, and -1 is a client without one.
func build(number int, commit string) string {
	switch number {
	case -1:
		return ""
	case 0:
		return "dev"
	default:
		return fmt.Sprintf("v0.1.0-dev.%d+%s%d", number, commit, number)
	}
}

// difference is what an error has to say about two builds. The order comes from their
// numbers alone.
func difference(own, server int, ours, theirs, process string) string {
	restart := "Stop the server" + process + " and start it again: afakt server start"

	switch {
	case own < 0, ours == theirs:
		return ""
	case own == 0, server == 0, own == server:
		return fmt.Sprintf("The running afakt server (%s) and this afakt (%s) have different "+
			"versions. %s", theirs, ours, restart)
	case server < own:
		return fmt.Sprintf("The running afakt server (%s) is older than this afakt (%s). %s",
			theirs, ours, restart)
	default:
		return fmt.Sprintf("This afakt (%s) is older than the running afakt server (%s). "+
			"Update it.", ours, theirs)
	}
}

// outcome is an answer to the command, and the error that it gives without a word about
// versions.
type outcome struct {
	status     int
	body, text string
	asks       bool // The version of the server can explain it.
}

func refused(status int, code string, asks bool) outcome {
	body := `{"code":"` + serverv1.Value(code) + `","detail":"no"}`

	return outcome{status, body, code + ": no", asks}
}

func unread(status int, body string) outcome {
	return outcome{status, body, fmt.Sprintf("server-error: The afakt server gave an answer with "+
		"status %d that this command can't read. The server's log can say why.", status), true}
}

// want is the whole error, with what it has to say about versions.
func (o outcome) want(versions string) string {
	switch {
	case !o.asks || versions == "":
		return o.text
	case strings.HasPrefix(o.text, "server-error: "):
		return "version-mismatch: " + versions
	default:
		return o.text + ". " + versions
	}
}

// statusAnswers is what a server with this version can do with the question about it. Only
// the first two answers are usable.
func statusAnswers(version string) []string {
	return []string{
		answered(http.StatusOK, `{"version":"`+version+`","pid":4711,"requests":0,"new":1}`),
		answered(http.StatusOK, `{"version":"`+version+`","pid":1}`),
		"", // Silence.
		hangsUp,
		answered(http.StatusOK, "text"),
		answered(http.StatusBadGateway, `{"version":"`+version+`","pid":4711}`),
		answered(http.StatusOK, `{"pid":4711}`),
		answered(http.StatusOK, `{"version":"`+version+`"}`),
		answered(http.StatusOK, `{"version":"v1.0.0\u001b[2J","pid":4711}`),
	}
}

// An error says which versions differ only if that can explain it. The client sends the
// command's request once, and asks for the version at most once, for 4 seconds.
func TestOtherVersion(t *testing.T) {
	t.Parallel()

	outcomes := []outcome{
		{http.StatusOK, profile, "<nil>", false},
		refused(http.StatusServiceUnavailable, "audit-unavailable", false),
		refused(http.StatusBadRequest, "invalid-request", true),
		refused(http.StatusUnprocessableEntity, "unknown-provider", true),
		refused(http.StatusUnprocessableEntity, "unknown-type", true),
		unread(http.StatusNotFound, "404 page not found"),
		unread(http.StatusOK, `{"`+madeUp+`":1}`),
	}

	rapid.Check(t, func(run *rapid.T) {
		own := rapid.IntRange(-1, 12).Draw(run, "own")
		server := rapid.IntRange(0, 12).Draw(run, "server")
		commit := rapid.SampledFrom([]string{"abc", "def"}).Draw(run, "commit")
		ours, theirs := build(own, "abc"), build(server, commit)
		outcome := rapid.SampledFrom(outcomes).Draw(run, "outcome")

		statuses := statusAnswers(theirs)
		choice := max(0, rapid.IntRange(-6, len(statuses)-1).Draw(run, "status"))

		// Together, the two answers can take longer than the limit of the command's request.
		waits := []time.Duration{0, 3 * time.Second}
		use := running{
			answer: answered(outcome.status, outcome.body), status: statuses[choice], asked: nil,
			answerAfter: 3 * rapid.SampledFrom(waits).Draw(run, "answer after"),
			statusAfter: rapid.SampledFrom(waits).Draw(run, "status after"),
		}

		took, asked := use.answerAfter, []string{asksCreate}
		if outcome.asks && own >= 0 {
			asked = append(asked, asksStatus)
			took += use.statusAfter

			if statuses[choice] == "" {
				took = use.answerAfter + 4*time.Second
			}
		}

		versions := ""
		if process := []string{", which is process 4711,", ""}; choice < len(process) {
			versions = difference(own, server, ours, theirs, process[choice])
		}

		want := outcome.want(versions)

		synctest.Test(t, func(t *testing.T) {
			got, after := use.ask(t, ours, func(ctx context.Context, client *Client) error {
				_, err := client.CreateLLMProfile(ctx, "claude-code", "primary", "secret_1")

				return err
			})
			if got != want || after != took || !slices.Equal(use.asked, asked) {
				run.Errorf("got %q after %s and %q, want %q after %s and %q",
					got, after, use.asked, want, took, asked)
			}
		})
	})
}

// The status is the answer to its own question, so the client doesn't ask again.
func TestOtherVersionOfStatus(t *testing.T) {
	t.Parallel()

	const newer = `{"version":"v0.1.0-dev.10+abc","pid":4711,"requests":0,"new":1}`

	for _, test := range []struct{ own, answer, want string }{
		{"v0.1.0-dev.9+abc", answered(http.StatusOK, newer), "version-mismatch: This afakt " +
			"(v0.1.0-dev.9+abc) is older than the running afakt server (v0.1.0-dev.10+abc). " +
			"Update it."},
		{"v0.1.0-dev.10+def", answered(http.StatusOK, newer), "version-mismatch: " + difference(10, 10,
			"v0.1.0-dev.10+def", "v0.1.0-dev.10+abc", ", which is process 4711,")},
		{"", answered(http.StatusOK, newer), unread(http.StatusOK, "").want("")},
		{"dev", answered(http.StatusNotFound, "no"), unread(http.StatusNotFound, "").want("")},
	} {
		synctest.Test(t, func(t *testing.T) {
			var use running

			use.status = test.answer

			got, _ := use.ask(t, test.own, func(ctx context.Context, client *Client) error {
				_, err := client.ServerStatus(ctx)

				return err
			})
			if got != test.want || !slices.Equal(use.asked, []string{asksStatus}) {
				t.Errorf("got %q after %q, want %q after one request", got, use.asked, test.want)
			}
		})
	}
}

// A question about the version would make Watch late, because this server never answers it.
func TestWatchAsksNoVersion(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var use running

		use.answer = answered(http.StatusServiceUnavailable, "down")

		got, took := use.ask(t, "dev", func(ctx context.Context, client *Client) error {
			watched, cancel := client.Watch(ctx)
			defer cancel()

			<-watched.Done()

			return context.Cause(watched)
		})
		if !strings.HasPrefix(got, "server-stopped: ") || took > 3*time.Second ||
			!slices.Equal(use.asked, []string{"GET /healthz", "GET /healthz"}) {
			t.Errorf("got %q after %s and %q, want server-stopped after two probes",
				got, took, use.asked)
		}
	})
}
