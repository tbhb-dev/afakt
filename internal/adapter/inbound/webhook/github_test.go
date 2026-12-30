// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/domain/event"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	key     = "test"
	commit  = "6dcb09b5b57875f334f61aebed695e2e4193db5e"
	payload = `{"number":42,"repository":{"id":1296269},"installation":{"id":12345678},` +
		`"pull_request":{"head":{"sha":"` + commit + `"},"updated_at":"2026-01-15T09:30:00Z"}}`
)

var errAway = errors.New("NATS is away")

func keyOf(text string) func() secret.Bytes {
	return func() secret.Bytes { return secret.NewBytes([]byte(text)) }
}

// A refusal that leaves the body unread is sent at once, while the body is still unsent. It
// needs a real socket, because net/http decides there when the answer leaves.
func TestAnswersBeforeTheBody(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ secret, header string }{
		"no secret":    {"", "X-Hub-Signature-256: sha256=00\r\n"},
		"no signature": {key, ""},
		"too large":    {key, "X-Hub-Signature-256: sha256=00\r\n"},
	} {
		server := httptest.NewServer(webhook.GitHub(slog.New(slog.DiscardHandler),
			keyOf(test.secret), nil))
		t.Cleanup(server.Close)

		var dialer net.Dialer

		conn, err := dialer.DialContext(t.Context(), "tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)

			return
		}

		t.Cleanup(func() { _ = conn.Close() })

		length, status := "9", http.StatusUnauthorized
		if name == "too large" {
			length, status = "5242881", http.StatusRequestEntityTooLarge
		}

		_, err = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: a\r\nContent-Length: "+
			length+"\r\n"+test.header+"\r\n")
		err = errors.Join(err, conn.SetReadDeadline(time.Now().Add(2*time.Second)))

		response, readErr := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil || readErr != nil {
			t.Fatal(name, err, readErr)

			return
		}

		if response.StatusCode != status || !response.Close {
			t.Error(name, response.Status, response.Close)
		}

		_ = response.Body.Close()
	}
}

// request is a pull_request webhook as GitHub sends it, signed with key.
func request(t *testing.T, body string) *http.Request {
	t.Helper()

	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(body))
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/webhooks/github", strings.NewReader(body),
	)
	req.Header.Set("X-Github-Event", "pull_request")
	req.Header.Set("X-Github-Delivery", "72d3162e")
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

	return req
}

// unread fails the test if the handler reads the body.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("the handler read the body")

	return 0, io.EOF
}

type delivery struct {
	name, body string
	status     int
	// logged is a part of the log, which is empty without one. hidden isn't in the log.
	logged, hidden string
	change         func(*testing.T, *http.Request)
}

// check compares the answer and the log. Only a 202 publishes.
func (d delivery) check(t *testing.T, status, calls int, said string) {
	t.Helper()

	want := 0
	if d.status == http.StatusAccepted {
		want = 1
	}

	if status != d.status || calls != want {
		t.Errorf("status %d and %d calls, want %d and %d", status, calls, d.status, want)
	}

	_, said, _ = strings.Cut(said, " ") // A line's time can contain a forbidden text.

	if (d.logged == "") != (said == "") || !strings.Contains(said, d.logged) ||
		d.hidden != "" && strings.Contains(said, d.hidden) {
		t.Errorf("log %q, want %q without %q", said, d.logged, d.hidden)
	}
}

// with is payload with one part replaced.
func with(old, replacement string) string { return strings.Replace(payload, old, replacement, 1) }

// wrong is a signed webhook with a value in the wrong form.
func wrong(name, body, field, hidden string) delivery {
	return delivery{
		name,
		body,
		http.StatusUnprocessableEntity,
		"field=" + field + "\n",
		hidden,
		nil,
	}
}

func deliveries() []delivery {
	full := payload + strings.Repeat(" ", 5<<20-len(payload))
	header := func(name, value string) func(*testing.T, *http.Request) {
		return func(_ *testing.T, req *http.Request) { req.Header.Set(name, value) }
	}
	badID := wrong("delivery ID", payload, "X-GitHub-Delivery", "not_an_id")
	badID.change = header("X-Github-Delivery", "not_an_id")

	return append(declaredLengths(full), []delivery{
		{"published", payload, http.StatusAccepted, "", "", nil},
		{"at the limit", full, http.StatusAccepted, "", "", nil},
		{
			"installation unread",
			with(`{"id":12345678}`, `"sneaky"`),
			http.StatusAccepted,
			"",
			"",
			nil,
		},
		{
			"no time", `{"number":1,"repository":{"id":2},` +
				`"pull_request":{"head":{"sha":"` + commit + commit[:24] + `"}}}`,
			http.StatusAccepted, "", "", nil,
		},
		{
			"ends early", payload, http.StatusUnauthorized, refusedLine(1, 0, 0, 0, ""), commit,
			func(_ *testing.T, req *http.Request) {
				req.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))
			},
		},
		{
			"no signature", payload, http.StatusUnauthorized, refusedLine(1, 0, 0, 0, ""), commit,
			func(t *testing.T, req *http.Request) {
				t.Helper()
				req.Header.Del("X-Hub-Signature-256")
				req.Body = io.NopCloser(unread{t})
			},
		},
		{"other event", payload, http.StatusNoContent, "", "", header("X-Github-Event", "push")},
		badID,
		wrong("not JSON", `{"number":sneaky}`, "body", "sneaky"),
		wrong("not an object", `["sneaky"]`, "body", "sneaky"),
		wrong("number as text", with(`:42`, `:"4242"`), "number", "4242"),
		wrong("number zero", with(`:42`, `:0`), "number", "sneaky"),
		wrong("21 digits", with(`:42`, `:`+strings.Repeat("7", 21)), "number", "7777"),
		wrong("repository", with(`{"id":1296269}`, `"sneaky"`), "repository", "sneaky"),
		wrong("repository ID", with(`1296269`, `1.5`), "repository.id", "1.5"),
		wrong("commit", with(commit, "SNEAKY"), "pull_request.head.sha", "SNEAKY"),
		wrong("time", with("2026-01-15T09:30:00Z", "sneaky"), "pull_request.updated_at", "sneaky"),
	}...)
}

// declaredLengths are bodies around the limit, with and without their length declared.
// full is a body at the limit.
func declaredLengths(full string) []delivery {
	large, refused := full+" ", http.StatusRequestEntityTooLarge
	logged := refusedLine(0, 1, 0, 0, "")
	declare := func(length int64) func(*testing.T, *http.Request) {
		return func(_ *testing.T, req *http.Request) { req.ContentLength = length }
	}

	return []delivery{
		{"too big", large, refused, logged, commit, nil}, // TestAnswersBeforeTheBody: unread.
		{"unknown length at the limit", full, http.StatusAccepted, "", "", declare(-1)},
		{"unknown length too big", large, refused, logged, commit, declare(-1)},
		{
			"shorter than declared", payload, http.StatusUnauthorized,
			refusedLine(1, 0, 0, 0, ""), commit, declare(int64(len(payload)) + 1),
		},
	}
}

func TestGitHub(t *testing.T) {
	t.Parallel()

	for _, testCase := range deliveries() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			calls := 0
			handler := webhook.GitHub(slog.New(slog.NewTextHandler(&logs, nil)), keyOf(key),
				func(context.Context, event.External) error {
					calls++

					return nil
				})
			req := request(t, testCase.body)

			if testCase.change != nil {
				testCase.change(t, req)
			}

			rec := httptest.NewRecorder()
			handler(rec, req)

			testCase.check(t, rec.Code, calls, logs.String())
		})
	}
}

// Without a secret, the handler refuses before it reads the body.
func TestGitHubWithoutSecret(t *testing.T) {
	t.Parallel()

	req := request(t, payload)
	req.Body = io.NopCloser(unread{t})
	rec := httptest.NewRecorder()
	webhook.GitHub(slog.New(slog.DiscardHandler), keyOf(""), nil)(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Error("status", rec.Code)
	}
}

// The copy of the key can be empty a moment after it wasn't. A request asks for it once,
// so no second answer lets a body through that anybody can sign: one under the empty key.
func TestKeyReadOnce(t *testing.T) {
	t.Parallel()

	for signedWith, status := range map[string]int{
		key: http.StatusAccepted, "": http.StatusUnauthorized,
	} {
		reads := 0
		handler := webhook.GitHub(slog.New(slog.DiscardHandler), func() secret.Bytes {
			if reads++; reads > 1 {
				return secret.Bytes{}
			}

			return keyOf(key)()
		}, func(context.Context, event.External) error { return nil })
		mac := hmac.New(sha256.New, []byte(signedWith))
		_, _ = mac.Write([]byte(payload))
		req := request(t, payload)
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

		if got := serve(handler, req).Code; got != status || reads != 1 {
			t.Errorf("signed with %q: status %d after %d reads of the key", signedWith, got, reads)
		}
	}
}

// slow is a body that takes three seconds to arrive.
type slow struct{ io.Reader }

func (s slow) Read(into []byte) (int, error) {
	n, err := s.Reader.Read(into)
	if n > 0 {
		time.Sleep(3 * time.Second)
	}

	return n, err
}

func waits(ctx context.Context, _ event.External) error {
	<-ctx.Done()

	return ctx.Err()
}

// A publish that fails, or that waits, gets 503 four seconds after the start at most,
// also after a slow upload.
func TestGitHubPublishFails(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name    string
		publish func(context.Context, event.External) error
		after   time.Duration
		logged  string
		slow    bool
	}{
		{"fails", func(context.Context, event.External) error { return errAway }, 0, "NATS is away", false},
		{"waits", waits, 4 * time.Second, "deadline exceeded", false},
		{"slow upload", waits, 4 * time.Second, "deadline exceeded", true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var logs bytes.Buffer

				log := slog.New(slog.NewTextHandler(&logs, nil))
				rec, start := httptest.NewRecorder(), time.Now()
				req := request(t, payload)

				if testCase.slow {
					req.Body = io.NopCloser(slow{req.Body})
				}

				webhook.GitHub(log, keyOf(key), testCase.publish)(rec, req)

				if rec.Code != http.StatusServiceUnavailable ||
					time.Since(start) != testCase.after {
					t.Errorf("status %d after %s", rec.Code, time.Since(start))
				}

				if !strings.Contains(logs.String(), testCase.logged) ||
					!strings.Contains(logs.String(), "delivery=72d3162e") {
					t.Error("the log lacks the error or the delivery:", logs.String())
				}
			})
		})
	}
}
