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

const (
	answers = "answers"
	refuses = "refuses the connection"
	hangsUp = "hangs up without an answer"
	stalls  = "never answers"
	halts   = "stops inside its answer"
)

// probe is what the server does with one probe, and how long it takes to do it.
type probe struct {
	does  string
	after time.Duration
}

// result says how long the client waits for the probe, and whether it's a miss.
func (p probe) result() (time.Duration, bool) {
	switch p.does {
	case answers, hangsUp:
		return p.after, p.does == hangsUp
	case refuses:
		return 0, true
	default:
		return time.Second, true
	}
}

func (p probe) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil || request.URL.Path != "/healthz" {
		return
	}

	<-time.After(p.after)

	switch p.does {
	case hangsUp:
		return
	case answers:
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")
	case halts:
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{")
	}

	_, _ = io.Copy(io.Discard, conn) // Until the client closes the connection.
}

// probes draws what a server does with one probe after another. After the last of them, it
// does the same with every later one, which is never an answer.
func probes() *rapid.Generator[[]probe] {
	draw := func(kinds ...string) *rapid.Generator[probe] {
		return rapid.Custom(func(run *rapid.T) probe {
			after := time.Duration(rapid.IntRange(0, 999).Draw(run, "ms")) * time.Millisecond

			return probe{rapid.SampledFrom(kinds).Draw(run, "does"), after}
		})
	}

	return rapid.Custom(func(run *rapid.T) []probe {
		// Half of these are answers, so that many cases have a single miss.
		before := rapid.SliceOfN(
			draw(answers, answers, answers, answers, refuses, hangsUp, stalls, halts), 0, 12,
		).Draw(run, "before")

		return append(before, draw(refuses, hangsUp, stalls, halts).Draw(run, "last"))
	})
}

// report says when Watch has to report the server: at the second miss in a row, with a
// probe each second. It also says how long the server was silent by then.
func report(plan []probe) (time.Duration, time.Duration) {
	var answered time.Duration

	for number, missed := 1, 0; ; number++ {
		took, miss := plan[min(number, len(plan))-1].result()
		ended := time.Duration(number)*time.Second + took

		switch {
		case !miss:
			answered, missed = ended, 0
		case missed == 1:
			return ended, ended - answered
		default:
			missed++
		}
	}
}

// server is a fake server in memory, and keeps the client's end of each connection.
type server struct {
	plan    []probe
	conns   []net.Conn
	overlap bool
}

func (s *server) open(context.Context) (net.Conn, error) {
	s.overlap = s.overlap || s.busy()
	next := s.plan[min(len(s.conns), len(s.plan)-1)]
	near, far := net.Pipe()
	s.conns = append(s.conns, near)

	if next.does == refuses {
		return nil, errors.Join(errStop, near.Close())
	}

	go next.serve(far)

	return near, nil
}

// busy says whether the last connection is still open.
func (s *server) busy() bool {
	return len(s.conns) > 0 && s.conns[len(s.conns)-1].SetDeadline(time.Time{}) == nil
}

// watching is one use of Watch, and what came of it.
type watching struct {
	server

	cancels bool          // The caller cancels the watch, and not its own context.
	leaves  time.Duration // When the caller does so.

	took  time.Duration
	cause error
	late  bool // A probe ran after the end.
}

func (w *watching) run(t *testing.T) {
	t.Helper()

	client := at("")
	client.open = w.open

	ctx, leave := context.WithCancelCause(t.Context())
	defer leave(nil)

	watched, cancel := client.Watch(ctx)
	defer cancel()

	start := time.Now()

	select {
	case <-watched.Done():
	case <-time.After(w.leaves):
		if w.cancels {
			cancel()
		} else {
			leave(errStop)
		}
	}

	<-watched.Done()

	w.took, w.cause = time.Since(start), context.Cause(watched)

	synctest.Wait()

	probed, open := len(w.conns), w.busy()

	<-time.After(5 * time.Second)

	w.late = open || len(w.conns) > probed
}

// wants says how the watch has to end, and when.
func (w *watching) wants(due time.Duration) (bool, time.Duration) {
	failure, reported := errors.AsType[*errs.CodeError](w.cause)

	switch {
	case w.leaves > due:
		return reported && failure.Code == "server-stopped", due
	case w.cancels:
		return errors.Is(w.cause, context.Canceled), w.leaves
	default:
		return errors.Is(w.cause, errStop), w.leaves
	}
}

// Watch reports a server at its second miss in a row and never earlier, unless the caller
// leaves first. The bubble also fails if a goroutine stays.
func TestWatch(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var use watching

		use.plan = probes().Draw(run, "probes")
		use.cancels = rapid.Bool().Draw(run, "cancels")
		// Half a millisecond keeps this apart from everything that the server does.
		use.leaves = time.Duration(rapid.IntRange(0, 16_000).Draw(run, "leaves"))*time.Millisecond +
			time.Millisecond/2

		synctest.Test(t, use.run)

		due, silent := report(use.plan)
		if silent > 3*time.Second {
			run.Fatalf("the server was silent for %s", silent)
		}

		if use.overlap || use.late {
			run.Fatalf("probes overlap: %t, or outlive the watch: %t", use.overlap, use.late)
		}

		if right, at := use.wants(due); !right || use.took != at {
			run.Fatalf("got %v after %s, want the end after %s", use.cause, use.took, at)
		}
	})
}
