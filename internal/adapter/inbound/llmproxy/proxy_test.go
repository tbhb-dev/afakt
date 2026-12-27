// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/port"
)

// workload is a proxy that runs, and what its harness trusts.
type workload struct {
	proxy *llmproxy.Proxy
	roots *x509.CertPool
	end   func() // ends the workload and waits for the proxy
}

// start runs a proxy. It has to be called in a bubble, which then fails a test
// that leaves a goroutine behind.
func start(t *testing.T, server link, localTokenHosts ...string) workload {
	t.Helper()

	authority, roots := newCA(t, localTokenHosts...)

	proxy, err := llmproxy.New(authority, server, localTokenHosts...)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		proxy.Run(ctx)
	}()

	end := func() {
		cancel()
		<-done
	}
	t.Cleanup(end)

	return workload{proxy: proxy, roots: roots, end: end}
}

func (w workload) connect(t *testing.T) *llmproxy.Tunnel {
	t.Helper()

	return w.connectHost(t, network.ModelName)
}

func (w workload) connectHost(t *testing.T, name string) *llmproxy.Tunnel {
	t.Helper()

	conn, err := w.proxy.Dial(t.Context(), name, 443)

	// The guest connection finds a longer write limit on a Tunnel.
	tunnel, ok := conn.(*llmproxy.Tunnel)
	if err != nil || !ok {
		t.Fatalf("got %T, %v", conn, err)
	}

	t.Cleanup(func() { _ = tunnel.Close() })

	return tunnel
}

// dial opens a connection and does the harness's side of TLS.
func (w workload) dial(t *testing.T) agent {
	t.Helper()

	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.RootCAs = w.roots
	config.ServerName = network.ModelName
	config.NextProtos = []string{"h2", "http/1.1"}

	conn := tls.Client(w.connect(t), &config)

	err := conn.HandshakeContext(t.Context())
	if err != nil || conn.ConnectionState().NegotiatedProtocol != "http/1.1" {
		t.Fatalf("%v, %q", err, conn.ConnectionState().NegotiatedProtocol)
	}

	return agent{Conn: conn, answers: bufio.NewReader(conn)}
}

// TestHarness talks to the proxy as Claude Code does.
func TestHarness(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const (
			fields = "POST /v1/messages?beta=true HTTP/1.1\r\n" +
				"Accept: application/json\r\nUser-Agent: claude-cli/2.1.0 (external, cli)\r\n" +
				"X-Stainless-Retry-Count: 0\r\nanthropic-beta: oauth-2025-04-20\r\n" +
				"anthropic-version: 2023-06-01\r\nauthorization: Bearer inert\r\n" +
				"content-type: application/json\r\nx-app: cli\r\n"
			rest = "Host: llm.afakt.internal\r\nContent-Length: 15\r\n\r\n"
			body = `{"stream":true}`
		)

		var got []string

		server := func(_ context.Context, message io.Reader) (port.ModelResponse, error) {
			all, err := io.ReadAll(message)
			got = append(got, string(all))
			answer, events := io.Pipe()

			go func() {
				for range 20 {
					time.Sleep(time.Minute)

					_, _ = io.WriteString(events, "data: x\n\n")
				}

				_ = events.Close()
			}()

			return ok(answer), err
		}

		client := start(t, server).dial(t)

		for range 2 {
			client.send(fields + "Connection: keep-alive\r\nExpect: 100-continue\r\n" + rest)

			interim := client.receive(t)

			client.send(body)

			want := "200  false " + strings.Repeat("data: x\n\n", 20) + "<nil>"
			if answer := client.receive(t); interim != "100  false <nil>" || answer != want {
				t.Fatalf("%q, then %q", interim, answer)
			}
		}

		want := fields + rest + body
		if len(got) != 2 || got[0] != want || got[1] != want {
			t.Errorf("the server got %q", got)
		}
	})
}

func TestSixteenAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		proxy := start(t, func(ctx context.Context, message io.Reader) (port.ModelResponse, error) {
			<-release

			return echo(ctx, message)
		})

		agents := make([]agent, 16)
		for index := range agents {
			agents[index] = proxy.dial(t)
			agents[index].send(plain)
		}

		_, err := proxy.proxy.Dial(t.Context(), network.ModelName, 443)
		if !errors.Is(err, llmproxy.ErrBusy) {
			t.Errorf("the 17th: %v", err)
		}

		close(release)

		for _, client := range agents {
			if got := client.receive(t); got != "200  false "+plain+"<nil>" {
				t.Errorf("%q", got)
			}
		}

		_ = agents[0].Close()

		synctest.Wait()
		proxy.dial(t)
	})
}

func TestWorkloadEnd(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		proxy := start(t, func(ctx context.Context, message io.Reader) (port.ModelResponse, error) {
			_, _ = io.Copy(io.Discard, message)
			answer, events := io.Pipe()

			context.AfterFunc(ctx, func() { _ = events.CloseWithError(ctx.Err()) })

			return ok(answer), nil
		})

		proxy.connect(t) // in its handshake
		proxy.dial(t)    // idle
		proxy.dial(t).send(line + "Content-Length: 9\r\n\r\n")
		proxy.dial(t).send(plain) // never reads its answer
		streaming := proxy.dial(t)
		streaming.send(plain)

		response, err := http.ReadResponse(streaming.answers, nil)
		if err != nil || response == nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		proxy.end()

		_, err = io.ReadAll(response.Body)
		if err == nil {
			t.Error("the answer looks whole")
		}

		_, err = proxy.proxy.Dial(t.Context(), network.ModelName, 443)
		if !errors.Is(err, llmproxy.ErrEnded) {
			t.Errorf("after the end: %v", err)
		}
	})
}

func TestTunnelWriteTimeout(t *testing.T) {
	t.Parallel()

	if got := new(llmproxy.Tunnel).WriteTimeout(); got != 5*time.Minute {
		t.Error(got)
	}
}

func TestConnectRefusals(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		proxy := start(t, echo)

		for name, number := range map[string]uint16{network.ModelName: 80, "example.com": 443} {
			_, err := proxy.proxy.Dial(t.Context(), name, number)
			if !errors.Is(err, llmproxy.ErrTarget) {
				t.Errorf("%s:%d: %v", name, number, err)
			}
		}

		var config tls.Config

		config.MinVersion = tls.VersionTLS13
		config.RootCAs = proxy.roots
		config.ServerName = "example.com"

		// A proxy that answered would fail at the certificate's name instead.
		var named x509.HostnameError

		err := tls.Client(proxy.connect(t), &config).HandshakeContext(t.Context())
		if err == nil || errors.As(err, &named) {
			t.Errorf("another name: %v", err)
		}
	})
}

func TestTimeLimits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		proxy := start(t, echo)
		// No handshake, and then no request.
		for _, test := range []struct {
			connect func() net.Conn
			after   time.Duration
		}{
			{func() net.Conn { return proxy.connect(t) }, 10 * time.Second},
			{func() net.Conn { return proxy.dial(t) }, time.Minute},
		} {
			conn, began := test.connect(), time.Now()

			read, err := conn.Read(make([]byte, 1))
			if read != 0 || !errors.Is(err, io.EOF) || time.Since(began) != test.after {
				t.Errorf("after %s: %d, %v", time.Since(began), read, err)
			}
		}

		// A head that stops halfway.
		client := proxy.dial(t)
		began := time.Now()

		client.send(line)

		got := client.receive(t)
		waited := time.Since(began)

		if !strings.HasPrefix(got, "408 head-timeout true ") || waited != 10*time.Second {
			t.Errorf("after %s: %q", waited, got)
		}

		// A harness that stops reading.
		near, far := net.Pipe()

		t.Cleanup(func() { _ = near.Close() })

		began = time.Now()

		go func() { _, _ = io.WriteString(near, plain) }()

		llmproxy.Serve(t.Context(), far, link(echo))

		if time.Since(began) != 5*time.Minute {
			t.Errorf("given up after %s", time.Since(began))
		}
	})
}
