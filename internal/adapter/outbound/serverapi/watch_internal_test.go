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

// Watch reports a server at its second miss in a row and never earlier, unless the caller
// leaves first. The bubble also fails if a goroutine stays.
func TestWatch(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var (
			fake    = server{plan: probes().Draw(run, "probes"), conns: nil, overlap: false}
			cancels = rapid.Bool().Draw(run, "cancels")
			// Half a millisecond keeps this apart from everything that the server does.
			leaves = time.Duration(rapid.IntRange(0, 16_000).Draw(run, "leaves")) *
				time.Millisecond + time.Millisecond/2
			took  time.Duration
			cause error
			late  bool
		)

		synctest.Test(t, func(t *testing.T) {
			client := at("")
			client.open = fake.open

			ctx, leave := context.WithCancelCause(t.Context())
			watched, cancel := client.Watch(ctx)
			start := time.Now()

			select {
			case <-watched.Done():
			case <-time.After(leaves):
				if cancels {
					cancel()
				} else {
					leave(errStop)
				}
			}

			<-watched.Done()

			took, cause = time.Since(start), context.Cause(watched)

			synctest.Wait()

			probed := len(fake.conns)
			late = fake.busy()

			<-time.After(5 * time.Second)

			late = late || len(fake.conns) > probed

			cancel()
			leave(nil)
		})

		due, silent := report(fake.plan)
		failure, reported := errors.AsType[*errs.CodeError](cause)

		switch {
		case fake.overlap, late:
			run.Fatalf("a probe overlaps with another: %t, or outlives the watch: %t", fake.overlap, late)
		case silent > 3*time.Second:
			run.Fatalf("the server was silent for %s", silent)
		case leaves < due && (took != leaves || cancels && !errors.Is(cause, context.Canceled) ||
			!cancels && !errors.Is(cause, errStop)):
			run.Fatalf("got %v after %s, want the caller's end after %s", cause, took, leaves)
		case leaves > due && (took != due || !reported || failure.Code != "server-stopped"):
			run.Fatalf("got %v after %s, want server-stopped after %s", cause, took, due)
		}
	})
}
