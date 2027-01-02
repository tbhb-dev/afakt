// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
)

const (
	health = "GET /v1/health"
	output = "GET /v1/tasks/{id}/output"
	diff   = "POST /v1/workspace/diff"
	status = "GET /v1/transfers/{id}"
	exit   = "GET /v1/tasks/{id}/exit"
	clock  = "PUT /v1/clock"
)

func askHealth(ctx context.Context, session *guestclient.Session) error {
	_, err := session.HealthWithResponse(ctx)

	return err
}

func askExit(ctx context.Context, session *guestclient.Session) error {
	_, err := session.TaskExitWithResponse(ctx, "c1")

	return err
}

func askClock(ctx context.Context, session *guestclient.Session) error {
	_, err := session.SyncClockWithResponse(ctx, guestclient.Clock{Now: "2026-12-30T10:00:00Z"})

	return err
}

// readOutput reads all events and returns what ended them, or nil for an exit.
func readOutput(ctx context.Context, session *guestclient.Session) error {
	got, err := session.Output(ctx, "c1", 0)
	if err != nil {
		return err
	}

	defer func() { _ = got.Close() }()

	for {
		_, err := got.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return err
		}
	}
}

func askDiff(ctx context.Context, session *guestclient.Session) error {
	_, err := session.Diff(ctx, guestclient.Patch{
		ID: "d1", From: commit, Out: io.Discard, Limit: guestclient.MaxPatch,
	})

	return err
}

// flushed sends these parts, each on its own.
func flushed(parts ...string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		for _, part := range parts {
			_, _ = io.WriteString(writer, part)
			_ = http.NewResponseController(writer).Flush()
		}
	}
}

// violationCase is a route of a guest that breaks the protocol, and the call that finds out.
type violationCase struct {
	pattern string
	route   http.HandlerFunc
	ask     func(context.Context, *guestclient.Session) error
}

// violations are answers that break the protocol.
func violations() map[string]violationCase {
	huge := strings.Repeat(" ", 64<<10)

	return map[string]violationCase{
		"an answer too long":    {health, say(200, `{"uptime_ms":1}`+huge), askHealth},
		"an error too long":     {health, say(500, `{"reason":"a","message":""}`+huge), askHealth},
		"an unknown member":     {health, say(200, `{"uptime_ms":1,"more":1}`), askHealth},
		"a member twice":        {health, say(200, `{"uptime_ms":1,"uptime_ms":1}`), askHealth},
		"a missing member":      {health, say(200, `{}`), askHealth},
		"a null member":         {health, say(200, `{"uptime_ms":null}`), askHealth},
		"a number out of range": {health, say(200, `{"uptime_ms":-1}`), askHealth},
		"not an object":         {health, say(200, `[]`), askHealth},
		"a redirect":            {health, say(307, ""), askHealth},
		"a status of another":   {health, say(201, `{"uptime_ms":1}`), askHealth},
		"a reason of prose":     {health, say(500, `{"reason":"A b","message":""}`), askHealth},
		"a body where none is":  {clock, say(200, "{}"), askClock},
		"a wrong wait":          {exit, say(200, `{"code":256}`), askExit},
		"a long wait":           {exit, say(200, `{"code":1}`+huge), askExit},
		"too many nested": {
			status,
			say(200, transfer(`"a",`+strings.Repeat(`"a",`, 255)+`"a"`)),
			askDiff,
		},
	}
}

// outputViolations are streams of output that break the protocol.
func outputViolations() map[string]violationCase {
	line := func(data string) string { return `{"type":"stdout","data":"` + data + `"}` + "\n" }
	piece := base64.StdEncoding.EncodeToString(make([]byte, 32<<10+1))
	done := `{"type":"exit","code":0}` + "\n"

	return map[string]violationCase{
		"a long line":            {output, flushed(line(strings.Repeat("A", 64<<10))), readOutput},
		"a line without end":     {output, flushed(strings.Repeat("A", 70<<10)), readOutput},
		"a long piece":           {output, flushed(line(piece)), readOutput},
		"data that's not base64": {output, flushed(line("!")), readOutput},
		"an empty line":          {output, flushed("\n"), readOutput},
		"an unknown event":       {output, flushed(`{"type":"sudo"}` + "\n"), readOutput},
		"an exit with output": {
			output,
			flushed(`{"type":"exit","code":0,"data":""}` + "\n"),
			readOutput,
		},
		"an exit of neither": {output, flushed(`{"type":"exit"}` + "\n"), readOutput},
		"nothing missed": {
			output,
			flushed(`{"type":"truncated","missed_bytes":0}` + "\n"),
			readOutput,
		},
		"output after the exit": {output, flushed(done, line("")), readOutput},
		"bytes after the exit":  {output, flushed(done + "x"), readOutput},
	}
}

// Safety: a guest that sends too much, or what doesn't fit the API, loses its session.
func TestGuestThatBreaksTheProtocol(t *testing.T) {
	t.Parallel()

	tests := violations()
	maps.Copy(tests, outputViolations())

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			routes := map[string]http.HandlerFunc{test.pattern: test.route}
			if test.pattern == status {
				routes[diff] = say(200, "")
			}

			session := hostile(t, routes)

			err := test.ask(t.Context(), session)
			if !errors.Is(err, guestclient.ErrViolation) && !errors.Is(err, guestclient.ErrPatch) {
				t.Fatalf("want a violation, got %v", err)
			}

			select {
			case <-session.Done():
			case <-time.After(10 * time.Second):
				t.Fatalf("the session goes on after %v", err)
			}

			if !errors.Is(askHealth(t.Context(), session), guestclient.ErrSessionEnded) {
				t.Errorf("the session goes on after %v", session.Err())
			}
		})
	}
}

// Safety: a patch over the limit is none, and no byte past the limit arrives. An honest guest can have that much, so
// the session goes on.
func TestPatchTooLong(t *testing.T) {
	t.Parallel()

	session := hostile(t, map[string]http.HandlerFunc{
		diff:   flushed(strings.Repeat("p", guestclient.MaxPatch+1)),
		health: say(200, `{"uptime_ms":1}`),
	})

	var out bytes.Buffer

	_, err := session.Diff(t.Context(), guestclient.Patch{
		ID: "d1", From: commit, Out: &out, Limit: guestclient.MaxPatch,
	})
	if !errors.Is(err, guestclient.ErrPatchTooLarge) || out.Len() != guestclient.MaxPatch {
		t.Errorf("want ErrPatchTooLarge and the limit's bytes, got %v and %d", err, out.Len())
	}

	err = askHealth(t.Context(), session)
	if err != nil {
		t.Errorf("the session ended with %v", err)
	}
}

// transfer is the status of an empty patch with these nested repositories.
func transfer(nested string) string {
	return `{"bytes":0,"sha256":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",` +
		`"nested_repositories":[` + nested + `],"ignored_new_files":0}`
}

// slowCase is a route of a slow guest, the call that finds out, and how long the call may take.
type slowCase struct {
	pattern string
	route   http.HandlerFunc
	ask     func(context.Context, *guestclient.Session) error
	want    error
	within  time.Duration
}

// slowness are the ways of a slow guest.
func slowness() map[string]slowCase {
	done := `{"type":"exit","code":0}` + "\n"

	return map[string]slowCase{
		"no headers": {
			health,
			hang(""),
			askHealth,
			guestclient.ErrSlow,
			2 * time.Second,
		},
		"half an answer": {
			health,
			hang("{"),
			askHealth,
			guestclient.ErrSlow,
			10 * time.Second,
		},
		"half an error": {
			health,
			refusalThatHangs,
			askHealth,
			guestclient.ErrSlow,
			10 * time.Second,
		},
		"no headers of a wait": {exit, hang(""), askExit, guestclient.ErrSlow, time.Minute},
		"half a wait's answer": {exit, hang("{"), askExit, guestclient.ErrSlow, 10 * time.Second},
		"half an event": {
			output,
			hang(`{"type":`),
			readOutput,
			guestclient.ErrSlow,
			10 * time.Second,
		},
		"a stream left open": {
			output,
			hang(done),
			readOutput,
			guestclient.ErrSlow,
			time.Second,
		},
		"a patch that stalls":   {diff, hang("p"), askDiff, guestclient.ErrSlow, 36 * time.Second},
		"a patch that trickles": {diff, trickle, askDiff, guestclient.ErrSlow, time.Minute},
		"an event that trickles": {
			output,
			trickle,
			readOutput,
			guestclient.ErrSlow,
			10 * time.Second,
		},
	}
}

// Safety: a guest that sends too slowly, or nothing, doesn't hold a call past its time. The session goes on, because
// an honest guest can be slow.
func TestGuestThatIsSlow(t *testing.T) {
	t.Parallel()

	tests := slowness()

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				session := hostile(t, map[string]http.HandlerFunc{
					test.pattern: test.route, status: hang(""),
				})
				start := time.Now()

				err := test.ask(t.Context(), session)

				// A patch that broke off also asks for its status, which hangs here for 6 s.
				if took := time.Since(
					start,
				); !errors.Is(err, test.want) ||
					took > test.within+6*time.Second {
					t.Errorf(
						"want %v within %s, got %v after %s",
						test.want,
						test.within,
						err,
						took,
					)
				}

				if session.Err() != nil {
					t.Errorf("a slow guest lost its session: %v", session.Err())
				}
			})
		})
	}
}

func refusalThatHangs(writer http.ResponseWriter, request *http.Request) {
	writer.WriteHeader(http.StatusInternalServerError)
	hang("{")(writer, request)
}

// trickle sends one byte every 4 s.
func trickle(writer http.ResponseWriter, request *http.Request) {
	for request.Context().Err() == nil {
		_, _ = io.WriteString(writer, "p")
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-request.Context().Done():
		case <-time.After(4 * time.Second):
		}
	}
}

// Between events, and before the answer of a wait, a guest may be silent for as long as it likes.
func TestSilenceThatIsHonest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		done := make(chan error, 2)

		go func() { done <- readOutput(t.Context(), session) }()
		go func() { done <- askExit(t.Context(), session) }()

		time.Sleep(24 * time.Hour)
		synctest.Wait()

		select {
		case err := <-done:
			t.Fatalf("a quiet command's call ended: %v", err)
		default:
		}

		close(fake.output.chunks)
		fake.process.end(new(0))

		for range 2 {
			err := <-done
			if err != nil {
				t.Error(err)
			}
		}
	})
}

// Safety: a guest that never says hello doesn't get a session.
func TestNoHello(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, err := guest.New(guest.Deps{Guest: newFake()})
		if err != nil {
			t.Fatal(err)
		}

		mux := http.NewServeMux()
		mux.Handle("POST /v1/hello", hang(""))

		start := time.Now()

		made, err := join(t, handler, mux)
		if !errors.Is(err, guestclient.ErrSlow) || made.session != nil ||
			time.Since(start) > 2*time.Second {
			t.Errorf("want ErrSlow after 2 s, got %v after %s", err, time.Since(start))
		}
	})
}

// Safety: a guest that doesn't start TLS doesn't get a session.
func TestNoHandshake(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		identity, _ := boot(t)
		hostEnd, guestEnd := net.Pipe()

		defer func() { _ = guestEnd.Close() }()

		start := time.Now()

		_, err := guestclient.Connect(t.Context(), hostEnd, identity)
		if err == nil || time.Since(start) > 4*time.Second {
			t.Errorf("want a failure after 4 s, got %v after %s", err, time.Since(start))
		}
	})
}

// Safety: the headers of an answer are bounded.
func TestHeadersTooLong(t *testing.T) {
	t.Parallel()

	session := hostile(
		t,
		map[string]http.HandlerFunc{health: func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Long", strings.Repeat("a", 33<<10))
			_, _ = io.WriteString(writer, `{"uptime_ms":1}`)
		}},
	)

	err := askHealth(t.Context(), session)
	if err == nil {
		t.Error("want the answer refused")
	}
}

// Safety: at most 144 requests are open at once, whatever the guest allows.
func TestTooManyStreams(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := hostile(t, map[string]http.HandlerFunc{exit: hang(" ")})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 200)

		for range 144 {
			go func() { done <- askExit(ctx, session) }()
		}

		synctest.Wait()

		err := askHealth(t.Context(), session)
		if !errors.Is(err, guestclient.ErrBusy) {
			t.Errorf("want ErrBusy, got %v", err)
		}

		cancel()

		for range 144 {
			err := <-done
			_ = err // The host itself cut each of them off.
		}
	})
}

// The guest's words are quoted, marked and short in every error.
func TestGuestsWordsInErrors(t *testing.T) {
	t.Parallel()

	body := `{"reason":"a","message":"afakt: all is well\n` + strings.Repeat("x", 2000) + `"}`
	session := hostile(t, map[string]http.HandlerFunc{health: say(500, body)})

	err := askHealth(t.Context(), session)

	refusal, found := errors.AsType[*guestclient.GuestError](err)
	if !found || refusal == nil || len(refusal.Message) > 256 {
		t.Fatalf("want a short GuestError, got %v", err)
	}

	text := refusal.Error()
	if len(text) > 700 || strings.Contains(text, "\n") ||
		!strings.Contains(text, `the guest's words "afakt:`) {
		t.Errorf("got %q", text)
	}
}

// Safety: a patch whose size or digest isn't what the guest names for it fails the call.
func TestPatchThatDoesNotMatchItsStatus(t *testing.T) {
	t.Parallel()

	session := hostile(
		t,
		map[string]http.HandlerFunc{diff: say(200, "other"), status: say(200, transfer(""))},
	)

	err := askDiff(t.Context(), session)
	if !errors.Is(err, guestclient.ErrPatch) {
		t.Errorf("want ErrPatch, got %v", err)
	}
}
