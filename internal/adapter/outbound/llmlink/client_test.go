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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/domain/port"
)

var errRefused = errors.New("connection refused")

// server is a fake afakt server in memory. While it's down, dials fail.
type server struct {
	conns  chan net.Conn
	closed chan struct{}
	down   atomic.Bool
	dialed sync.Map // The server's end of each connection.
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

	s.conns <- far

	return near, nil
}

// run starts a fake server and returns a client of it.
func run(t *testing.T, handler http.HandlerFunc) (*server, *llmlink.Client) {
	t.Helper()

	//nolint:exhaustruct_v5 // The zero values are up and empty.
	fake := &server{conns: make(chan net.Conn), closed: make(chan struct{})}

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5,gosec // A server in memory.
	web := &http.Server{Handler: handler, Protocols: &protocols}
	go func() { _ = web.Serve(fake) }()

	t.Cleanup(func() { _ = web.Close() })

	return fake, llmlink.New(fake.dial, "workload", "claude-code:one")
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

		_, client := run(t, echo(4*time.Minute))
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
		fake, client := run(t, echo(0))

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
