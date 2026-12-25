// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/domain/port"
)

var errRefused = errors.New("connection refused")

// server is a fake afakt server in memory. While it's down, dials fail.
type server struct {
	conns  chan net.Conn
	closed chan struct{}
	down   atomic.Bool
	frozen atomic.Bool
	dialed sync.Map // The server's end of each connection.
}

// frameGate lets the server keep reading while all its replies disappear.
type frameGate struct {
	net.Conn

	frozen *atomic.Bool
}

//nolint:wrapcheck // Preserve the connection's write errors.
func (g frameGate) Write(p []byte) (int, error) {
	if g.frozen.Load() {
		return len(p), nil
	}

	return g.Conn.Write(p)
}

func (s *server) Accept() (net.Conn, error) {
	select {
	case conn := <-s.conns:
		return conn, nil
	case <-s.closed:
		return nil, net.ErrClosed
	}
}

func (s *server) Close() error {
	close(s.closed)

	return nil
}

func (s *server) Addr() net.Addr { return &net.UnixAddr{Name: "fake", Net: "unix"} }

// stop refuses new connections and cuts the ones there are.
func (s *server) stop() {
	s.down.Store(true)
	s.dialed.Range(func(conn, _ any) bool {
		if closer, ok := conn.(io.Closer); ok {
			_ = closer.Close()
		}

		return true
	})
}

func (s *server) dial(context.Context) (net.Conn, error) {
	if s.down.Load() {
		return nil, errRefused
	}

	near, far := net.Pipe()
	s.dialed.Store(far, nil)

	s.conns <- frameGate{Conn: far, frozen: &s.frozen}

	return near, nil
}

// run starts a fake server and returns a client of it.
func run(t *testing.T, handler http.HandlerFunc) (*server, *llmlink.Client) {
	t.Helper()

	fake := startServer(t.Cleanup, handler)

	return fake, fake.link(func(context.Context) {})
}

func (s *server) link(hung func(context.Context)) *llmlink.Client {
	return llmlink.New(s.dial, "workload", "claude-code:one", hung)
}

func startServer(cleanup func(func()), handler http.HandlerFunc) *server {
	//nolint:exhaustruct_v5 // The zero values are up and empty.
	fake := &server{conns: make(chan net.Conn), closed: make(chan struct{})}

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5,gosec // A server in memory.
	web := &http.Server{Handler: handler, Protocols: &protocols}
	go func() { _ = web.Serve(fake) }()

	cleanup(func() { _ = web.Close() })

	return fake
}

// fetch sends message and reads the whole answer.
func fetch(ctx context.Context, client *llmlink.Client, message string) (string, error) {
	answer, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader(message))
	if err != nil {
		return "", fmt.Errorf("fetch: %w", err)
	}

	defer func() { _ = answer.Body.Close() }()

	body, err := io.ReadAll(answer.Body)

	return string(body), err
}

// echo answers with what arrived, in slow pieces.
func echo(head, gap time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		message, _ := io.ReadAll(request.Body)
		outer := strings.Join([]string{
			request.Method, request.URL.Path, request.Header.Get("Content-Type"),
			request.Header.Get("Afakt-Workload-Id"), request.Header.Get("Afakt-Profile"),
			request.Header.Get("X-Forwarded-Host"),
		}, " ")

		pause := head
		for _, piece := range []string{outer, "\n", string(message)} {
			time.Sleep(pause)
			pause = gap

			_, _ = io.WriteString(writer, piece) //nolint:gosec // Only the test reads it.
			_ = http.NewResponseController(writer).Flush()
		}
	}
}

func TestSend(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const outer = "POST /v1/llm/requests message/http workload claude-code:one " +
			"llm.afakt.internal\n"

		_, client := run(t, echo(4*time.Minute, 4*time.Minute))
		start := time.Now()

		got, err := fetch(t.Context(), client, "slow")
		if err != nil || got != outer+"slow" || time.Since(start) != 12*time.Minute {
			t.Errorf("after %s: %q, %v", time.Since(start), got, err)
		}

		large := strings.Repeat("a", 32<<20)

		got, err = fetch(t.Context(), client, large)
		if err != nil || got != outer+large {
			t.Errorf("32 MiB: %d bytes, %v", len(got), err)
		}
	})
}

func TestSixteenAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var here, requests sync.WaitGroup

		here.Add(16)

		_, client := run(t, func(_ http.ResponseWriter, request *http.Request) {
			_, _ = io.Copy(io.Discard, request.Body)

			here.Done()
			here.Wait()
		})

		for range 16 {
			requests.Go(func() {
				_, err := fetch(t.Context(), client, "one")
				if err != nil {
					t.Error(err)
				}
			})
		}

		requests.Wait()
	})
}

func TestCuts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ended := make(chan struct{})

		_, client := run(t, func(writer http.ResponseWriter, request *http.Request) {
			message, _ := io.ReadAll(request.Body)
			_, _ = io.WriteString(writer, "part")
			_ = http.NewResponseController(writer).Flush()

			if string(message) == "cut" {
				panic(http.ErrAbortHandler)
			}

			<-request.Context().Done()

			ended <- struct{}{}
		})

		got, err := fetch(t.Context(), client, "cut")
		if got != "part" || err == nil {
			t.Errorf("a cut answer looks like %q, %v", got, err)
		}

		// The caller ends the request, as when a harness goes away.
		ctx, cancel := context.WithCancel(t.Context())

		answer, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader("wait"))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = answer.Body.Close() }()

		cancel()

		<-ended
	})
}

func TestCutLeavesOthersRunning(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		_, client := run(t, func(writer http.ResponseWriter, request *http.Request) {
			message, _ := io.ReadAll(request.Body)
			if string(message) == "cut" {
				panic(http.ErrAbortHandler)
			}

			_ = http.NewResponseController(writer).Flush()

			<-release

			_, _ = io.WriteString(writer, "done")
		})

		other, err := client.Send(t.Context(), "llm.afakt.internal", strings.NewReader("stay"))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = other.Body.Close() }()

		_, cutErr := fetch(t.Context(), client, "cut")

		close(release)

		got, err := io.ReadAll(other.Body)
		if cutErr == nil || err != nil || string(got) != "done" {
			t.Errorf("cut: %v; other: %q, %v", cutErr, got, err)
		}
	})
}

func TestServerGoneAndBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fake, client := run(t, echo(0, 0))

		for _, running := range []bool{true, false, true} {
			if running {
				fake.down.Store(false)
			} else {
				fake.stop()
				synctest.Wait() // The client has seen its connection close.
			}

			_, err := fetch(t.Context(), client, "hi")

			unreachable := errors.Is(err, port.ErrModelServerUnreachable)
			if running != (err == nil) || running == unreachable {
				t.Errorf("running %v: %v", running, err)
			}
		}
	})
}

type reportKey struct{}

func TestSilentServer(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(run *rapid.T) {
		streams := rapid.IntRange(1, 16).Draw(run, "streams")
		cancelled := rapid.IntRange(0, streams).Draw(run, "early cancellations")
		leave := time.Duration(rapid.IntRange(1, 14).Draw(run, "cancellation second")) * time.Second
		warm := rapid.Bool().Draw(run, "warm connection")
		partial := rapid.Bool().Draw(run, "partial answer")

		rapid.SyncTest(run, func(run *rapid.T) {
			checkSilence(run, streams, cancelled, leave, warm, partial)
		})
	})
}

func waitingPeer(partial bool, arrivals *atomic.Int32) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		message, _ := io.ReadAll(req.Body)
		if string(message) != "wait" {
			_, _ = io.WriteString(writer, "ready")

			return
		}

		arrivals.Add(1)

		if partial {
			_, _ = io.WriteString(writer, "part")
			_ = http.NewResponseController(writer).Flush()
		}

		<-req.Context().Done()
	}
}

func checkSilence(run *rapid.T, streams, cancelled int, leave time.Duration, warm, partial bool) {
	var requests sync.WaitGroup

	var arrivals atomic.Int32

	fake := startServer(run.Cleanup, waitingPeer(partial, &arrivals))
	reports := make([]int, streams)
	client := fake.link(func(ctx context.Context) {
		if id, ok := ctx.Value(reportKey{}).(int); ok {
			reports[id]++
		} else {
			run.Error("reported silence on a control request")
		}
	})

	if warm {
		checkReady(client, run.Fatalf)
	}

	fake.frozen.Store(!partial)

	for i := range streams {
		requests.Go(func() { checkStream(run, client, i, partial, i < cancelled, leave) })
	}

	synctest.Wait()

	fake.frozen.Store(true)
	requests.Wait()
	// Even when every caller left early, let the connection's ping expire.
	time.Sleep(31 * time.Second)
	fake.frozen.Store(false)
	checkReady(client, run.Fatalf)

	for stream, got := range reports {
		if (stream < cancelled) != (got == 0) || got > 1 {
			run.Errorf("stream %d: %d reports, %d cancellations", stream, got, cancelled)
		}
	}

	if int(arrivals.Load()) != streams {
		run.Errorf("got %d arrivals for %d streams", arrivals.Load(), streams)
	}
}

func checkStream(
	run *rapid.T, client *llmlink.Client, stream int, partial, early bool, leave time.Duration,
) {
	limit, wantTime, want := 31*time.Second, 30*time.Second, os.ErrDeadlineExceeded
	if early {
		limit, wantTime, want = leave, leave, context.DeadlineExceeded
	}

	request := context.WithValue(context.Background(), reportKey{}, stream)

	ctx, cancel := context.WithTimeout(request, limit)
	defer cancel()

	start := time.Now()
	body, err := fetch(ctx, client, "wait")

	wantBody := ""
	if partial {
		wantBody = "part"
	}

	if body != wantBody || !errors.Is(err, want) || time.Since(start) != wantTime {
		run.Errorf("stream %d after %s: %q, %v, want %q, %v at %s",
			stream, time.Since(start), body, err, wantBody, want, wantTime)
	}
}

func checkReady(client *llmlink.Client, fail func(string, ...any)) {
	ctx, cancel := context.WithTimeout(context.Background(), 31*time.Second)
	defer cancel()

	answer, err := fetch(ctx, client, "ready")
	if err != nil || answer != "ready" {
		fail("live server: %q, %v", answer, err)
	}
}

func TestSlowServer(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(run *rapid.T) {
		seconds := rapid.IntRange(0, 1200)
		head := time.Duration(seconds.Draw(run, "head delay")) * time.Second
		gap := time.Duration(seconds.Draw(run, "piece delay")) * time.Second

		rapid.SyncTest(run, func(run *rapid.T) {
			fake := startServer(run.Cleanup, echo(head, gap))
			client := fake.link(func(context.Context) { run.Error("reported a responsive server") })
			start := time.Now()
			body, err := fetch(context.Background(), client, "slow")

			if err != nil || !strings.HasSuffix(body, "\nslow") || time.Since(start) != head+2*gap {
				run.Errorf("slow answer after %s: %q, %v", time.Since(start), body, err)
			}
		})
	})
}

func TestBlockedPreface(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		near, far := net.Pipe()
		defer func() { _ = far.Close() }()

		reports := 0
		client := llmlink.New(func(context.Context) (net.Conn, error) { return near, nil },
			"workload", "claude-code:one", func(context.Context) { reports++ })

		ctx, cancel := context.WithTimeout(t.Context(), 31*time.Second)
		defer cancel()

		_, err := fetch(ctx, client, "blocked")
		if !errors.Is(err, os.ErrDeadlineExceeded) || reports != 1 {
			t.Errorf("blocked preface: %v, %d reports", err, reports)
		}
	})
}

func TestLateReader(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fake := startServer(t.Cleanup, waitingPeer(true, new(atomic.Int32)))
		reports := 0
		client := fake.link(func(context.Context) { reports++ })

		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()

		for want := 1; want <= 2; want++ {
			answer, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader("wait"))
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = answer.Body.Close() })
			fake.frozen.Store(true)
			time.Sleep(31 * time.Second)
			fake.frozen.Store(false)
			checkReady(client, t.Fatalf)

			before := reports
			_, first := io.ReadAll(answer.Body)
			_, again := io.ReadAll(answer.Body)

			if !errors.Is(first, os.ErrDeadlineExceeded) ||
				!errors.Is(again, os.ErrDeadlineExceeded) {
				t.Errorf("late body reads: %v, %v", first, again)
			}

			if before != want-1 || reports != want {
				t.Errorf("reports %d to %d, want %d to %d", before, reports, want-1, want)
			}
		}

		fake.frozen.Store(true)
		time.Sleep(31 * time.Second)

		if reports != 2 {
			t.Errorf("losing an idle connection: %d reports, want 2", reports)
		}
	})
}
