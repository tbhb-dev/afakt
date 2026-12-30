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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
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

// dial ends when the request that wanted the connection is gone, or the server
// is. Go may start a second dial while the first one is still being set up,
// and nobody accepts it once the test is over.
func (s *server) dial(ctx context.Context) (net.Conn, error) {
	if s.down.Load() {
		return nil, errRefused
	}

	near, far := net.Pipe()
	s.dialed.Store(far, nil)

	select {
	case s.conns <- frameGate{Conn: far, frozen: &s.frozen}:
		return near, nil
	case <-ctx.Done():
	case <-s.closed:
	}

	_ = near.Close()
	_ = far.Close()

	return nil, net.ErrClosed
}

// run starts a fake server and returns a client of it.
func run(t *testing.T, handler http.HandlerFunc) *llmlink.Client {
	t.Helper()

	fake := startServer(t.Cleanup, handler)

	return fake.link(func(context.Context) {})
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
	_, answer, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader(message))
	if err != nil {
		return "", fmt.Errorf("fetch: %w", err)
	}

	defer func() { _ = answer.Close() }()

	body, err := io.ReadAll(answer)

	return string(body), err
}

// echo answers with what arrived, in slow pieces.
func echo(pause time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		message, _ := io.ReadAll(request.Body)
		outer := strings.Join([]string{
			request.Method, request.URL.Path, request.Header.Get("Content-Type"),
			request.Header.Get("Afakt-Workload-Id"), request.Header.Get("Afakt-Profile"),
			request.Header.Get("X-Forwarded-Host"),
		}, " ")

		for _, piece := range []string{outer, "\n", string(message)} {
			time.Sleep(pause)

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

		client := run(t, echo(4*time.Minute))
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

		client := run(t, func(_ http.ResponseWriter, request *http.Request) {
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

		client := run(t, func(writer http.ResponseWriter, request *http.Request) {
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

		_, answer, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader("wait"))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = answer.Close() }()

		cancel()

		<-ended
	})
}

func TestCutLeavesOthersRunning(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		client := run(t, func(writer http.ResponseWriter, request *http.Request) {
			message, _ := io.ReadAll(request.Body)
			if string(message) == "cut" {
				panic(http.ErrAbortHandler)
			}

			_ = http.NewResponseController(writer).Flush()

			<-release

			_, _ = io.WriteString(writer, "done")
		})

		_, other, err := client.Send(t.Context(), "llm.afakt.internal", strings.NewReader("stay"))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = other.Close() }()

		_, cutErr := fetch(t.Context(), client, "cut")

		close(release)

		got, err := io.ReadAll(other)
		if cutErr == nil || err != nil || string(got) != "done" {
			t.Errorf("cut: %v; other: %q, %v", cutErr, got, err)
		}
	})
}

func TestServerGoneAndBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fake := startServer(t.Cleanup, waitingPeer(false, new(atomic.Int32)))
		client := fake.link(func(context.Context) { t.Error("reported a server that stopped") })
		checkReady(client, t.Fatalf)

		result := make(chan error, 1)

		go func() {
			_, err := fetch(t.Context(), client, "wait")
			result <- err
		}()

		synctest.Wait()
		fake.frozen.Store(true)
		time.Sleep(20 * time.Second) // Close the socket during an unanswered ping.
		fake.stop()

		err := <-result
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("stopped server: %v", err)
		}

		_, err = fetch(t.Context(), client, "ready")
		if !errors.Is(err, models.ErrModelServerUnreachable) {
			t.Errorf("failed dial: %v", err)
		}

		fake.down.Store(false)
		fake.frozen.Store(false)
		checkReady(client, t.Fatalf)
	})
}

type reportKey struct{}

func TestSilentServer(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(run *rapid.T) {
		streams := rapid.IntRange(1, 16).Draw(run, "streams")
		cancelled := rapid.IntRange(0, streams).Draw(run, "early cancellations")
		leave := time.Duration(rapid.IntRange(1, 14).Draw(run, "cancellation second")) * time.Second
		partial := rapid.Bool().Draw(run, "partial answer")

		rapid.SyncTest(run, func(run *rapid.T) {
			checkSilence(run, streams, cancelled, leave, partial)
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

func checkSilence(run *rapid.T, streams, cancelled int, leave time.Duration, partial bool) {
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
	limit, wantTime, want := 31*time.Second, 30*time.Second, models.ErrModelServerHung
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
		pause := time.Duration(rapid.IntRange(0, 1200).Draw(run, "answer delay")) * time.Second

		rapid.SyncTest(run, func(run *rapid.T) {
			fake := startServer(run.Cleanup, echo(pause))
			client := fake.link(func(context.Context) { run.Error("reported a responsive server") })
			start := time.Now()
			_, err := fetch(context.Background(), client, "slow")

			if err != nil || time.Since(start) != 3*pause {
				run.Errorf("slow answer after %s: %v", time.Since(start), err)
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
		if !errors.Is(err, models.ErrModelServerHung) || reports != 1 {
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

		_, answer, err := client.Send(t.Context(), "llm.afakt.internal", strings.NewReader("wait"))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = answer.Close() }()

		fake.frozen.Store(true)
		time.Sleep(31 * time.Second)
		fake.frozen.Store(false)
		checkReady(client, t.Fatalf)

		for range 2 {
			_, err := io.ReadAll(answer)
			if !errors.Is(err, models.ErrModelServerHung) {
				t.Errorf("late body read: %v", err)
			}
		}

		if reports != 1 {
			t.Errorf("two reads produced %d reports, want 1", reports)
		}
	})
}

// A compressed answer arrives with its bytes, its Content-Encoding, and every value of its
// headers as the server sent them. Go's transport would unpack it, and drop the header, if
// the client let it ask for gzip itself.
func TestCompressedAnswer(t *testing.T) {
	t.Parallel()

	// "one " and "two" as a compressor flushes them.
	parts := [2]string{
		"\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\xca\xcfKU\x00\x00\x00\x00\xff\xff",
		"+)\xcf\x07\x00/\x89\x07\xcd\x07\x00\x00\x00",
	}
	second := make(chan struct{})
	client := run(t, func(writer http.ResponseWriter, request *http.Request) {
		if got := request.Header.Get("Accept-Encoding"); got != "" {
			t.Errorf("the link asked for %q itself", got)
		}

		writer.Header().Set("Content-Encoding", "gzip")
		writer.Header().Add("Set-Cookie", "c=d")
		writer.Header().Add("Set-Cookie", "a=b")
		_, _ = io.WriteString(writer, parts[0])
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-second:
			_, _ = io.WriteString(writer, parts[1])
		case <-request.Context().Done():
		}
	})

	// A client that unpacks the first part waits for more than arrives, and the end of
	// the context then fails the test in place of the time limit of the whole suite.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	response, answer, err := client.Send(ctx, "llm.afakt.internal", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = answer.Close() }()

	first := make([]byte, len(parts[0]))

	_, firstErr := io.ReadFull(answer, first)

	// The second part only goes out once the first has arrived.
	close(second)

	rest, restErr := io.ReadAll(answer)
	if firstErr != nil || restErr != nil || string(first)+string(rest) != parts[0]+parts[1] ||
		http.Header(response.Header).Get("Content-Encoding") != "gzip" ||
		!slices.Equal(response.Header["Set-Cookie"], []string{"c=d", "a=b"}) {
		t.Errorf(
			"got %q and %q with %v, errors %v, %v",
			first,
			rest,
			response.Header,
			firstErr,
			restErr,
		)
	}
}

// Whatever a program in a workload asks for, its request only ever goes to the server's
// route for model requests, never to the one of a launch's repository on the same socket.
func TestWorkloadReachesNoRepository(t *testing.T) {
	t.Parallel()

	const repository = "/v1/agent-launches/launch/repository"

	synctest.Test(t, func(t *testing.T) {
		var asked []string // Each request ends before the next one starts.

		client := run(t, func(_ http.ResponseWriter, request *http.Request) {
			_, _ = io.Copy(io.Discard, request.Body)

			asked = append(asked, request.Method+" "+request.URL.RequestURI())
		})

		for _, message := range []string{
			"GET " + repository + " HTTP/1.1\r\nHost: llm.afakt.internal\r\n\r\n",
			"GET " + repository + " HTTP/1.1\r\nHost: afakt\r\n\r\n",
			"GET http://afakt" + repository + " HTTP/1.1\r\nHost: afakt\r\n\r\n",
			"GET /../.." + repository + " HTTP/1.1\r\nHost: llm.afakt.internal\r\n\r\n",
			"POST " + repository + " HTTP/1.1\r\nHost: llm.afakt.internal\r\n" +
				"X-Http-Method-Override: GET\r\nContent-Length: 0\r\n\r\n",
		} {
			_, err := fetch(t.Context(), client, message)
			if err != nil {
				t.Error(err)
			}
		}

		want := slices.Repeat([]string{"POST /v1/llm/requests"}, 5)
		if !slices.Equal(asked, want) {
			t.Errorf("the server was asked %q", asked)
		}
	})
}
