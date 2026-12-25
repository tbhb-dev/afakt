// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/support/errs"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/adapter/outbound/serverapi:serverapi_test --test_arg=-rapid.seed=SEED

// What a server does with a probe. Everything but these two is what it sends before it
// falls silent.
const (
	refuses = "refuse the connection"
	hangsUp = "hang up"
	answers = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}"
	partial = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{"
)

// probe is what the server does with one probe, and how long it takes to do it.
type probe struct {
	does  string
	after time.Duration
}

// draw picks one of the ways, before a probe's limit of a second.
func draw(run *rapid.T, does ...string) probe {
	after := time.Duration(rapid.IntRange(0, 999).Draw(run, "ms")) * time.Millisecond

	return probe{rapid.SampledFrom(does).Draw(run, "does"), after}
}

// result says how long the client waits for the probe, and whether it's a miss.
func (p probe) result() (time.Duration, bool) {
	if p.does == "" || p.does == partial {
		return time.Second, true
	}

	return p.after, p.does != answers
}

func (p probe) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	request, err := http.ReadRequest(bufio.NewReader(conn))

	<-time.After(p.after)

	if err == nil && request.URL.Path == "/healthz" && p.does != hangsUp {
		_, _ = io.WriteString(conn, p.does)
		_, _ = io.Copy(io.Discard, conn) // Until the client closes the connection.
	}
}

// watching is one use of Watch with a fake server in memory, and what came of it. The
// server does the last of the plan with every later probe too.
type watching struct {
	plan   []probe
	leaves time.Duration // When the caller ends the watch.
	conns  []net.Conn    // The client's ends.
	took   time.Duration
	cause  error
	extra  bool // A probe overlapped with another, or outlived the watch.
}

func (w *watching) open(context.Context) (net.Conn, error) {
	w.extra = w.extra || w.busy()
	next := w.plan[min(len(w.conns), len(w.plan)-1)]
	near, far := net.Pipe()
	w.conns = append(w.conns, near)

	if next.does == refuses {
		_ = near.Close()

		<-time.After(next.after)

		return nil, errStop
	}

	go next.serve(far)

	return near, nil
}

// busy says whether the last connection is still open.
func (w *watching) busy() bool {
	return len(w.conns) > 0 && w.conns[len(w.conns)-1].SetDeadline(time.Time{}) == nil
}

// due says when Watch has to report the server: at the second miss in a row, with a probe
// each second. It also says how long the server was silent by then.
func (w *watching) due() (time.Duration, time.Duration) {
	var answered time.Duration

	for number, missed := 1, false; ; number++ {
		took, miss := w.plan[min(number, len(w.plan))-1].result()
		ended := time.Duration(number)*time.Second + took

		if miss && missed {
			return ended, ended - answered
		}

		missed = miss
		if !miss {
			answered = ended
		}
	}
}

// run ends the watch through its own function, or through the caller's context.
func (w *watching) run(t *testing.T, cancels bool) {
	t.Helper()

	client, start := at(""), time.Now()
	client.open = w.open
	ctx, leave := context.WithCancelCause(t.Context())
	watched, cancel := client.Watch(ctx)

	end := cancel
	if !cancels {
		end = func() { leave(errStop) }
	}

	time.AfterFunc(w.leaves, end)

	<-watched.Done()

	w.took, w.cause = time.Since(start), context.Cause(watched)

	synctest.Wait()

	probed, open := len(w.conns), w.busy()

	<-time.After(20 * time.Second) // Longer than any caller waits.

	w.extra = w.extra || open || len(w.conns) > probed

	cancel()
	leave(nil)
}

// Watch reports a server at its second miss in a row and never earlier, unless the caller
// leaves first. The bubble also fails if a goroutine stays.
func TestWatch(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var use watching

		// Many answers, so that a miss often has none beside it.
		does := []string{refuses, hangsUp, "", partial, answers, answers, answers}
		for range rapid.IntRange(0, 12).Draw(run, "before") {
			use.plan = append(use.plan, draw(run, does...))
		}

		use.plan = append(use.plan, draw(run, does[:4]...)) // No answer.
		// Half a millisecond keeps this apart from everything that the server does.
		use.leaves = time.Duration(rapid.IntRange(0, 16_000).Draw(run, "leaves"))*time.Millisecond +
			time.Millisecond/2
		cancels := rapid.Bool().Draw(run, "cancels")

		synctest.Test(t, func(t *testing.T) { use.run(t, cancels) })

		want, silent := use.due()
		failure, reported := errors.AsType[*errs.CodeError](use.cause)
		right := reported && failure.Code == "server-stopped" && silent <= 3*time.Second

		if use.leaves < want {
			want = use.leaves
			right = errors.Is(use.cause, errStop) != cancels &&
				errors.Is(use.cause, context.Canceled) == cancels
		}

		if !right || use.took != want || use.extra {
			run.Fatalf("got %v after %s, want the end after %s, without an extra probe: %t",
				use.cause, use.took, want, !use.extra)
		}
	})
}
