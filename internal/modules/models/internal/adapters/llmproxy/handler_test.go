// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmproxy"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

const extraName = "api.example.com"

// startExtra runs a proxy with handler for extraName, and returns an agent that has
// connected to it, and what ends the proxy.
func startExtra(t *testing.T, handler http.HandlerFunc) (agent, func()) {
	t.Helper()

	authority, roots := newCA(t, extraName)

	proxy, err := llmproxy.New(authority, link(echo),
		map[string]http.Handler{extraName: handler})
	if err != nil || proxy == nil {
		t.Fatal(err)

		return agent{Conn: nil, answers: nil}, nil // For the nil analyzer.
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

	raw, err := proxy.Dial(t.Context(), extraName, 443)
	if err != nil {
		t.Fatal(err)
	}

	var config tls.Config

	config.MinVersion, config.RootCAs, config.ServerName = tls.VersionTLS13, roots, extraName

	conn := tls.Client(raw, &config)

	t.Cleanup(func() { _ = raw.Close() })

	err = conn.HandshakeContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return agent{Conn: conn, answers: bufio.NewReader(conn)}, end
}

// The handler of an extra host gets each request for its name, on one connection,
// and none for another name.
func TestExtraHost(t *testing.T) {
	t.Parallel()

	client, _ := startExtra(t, func(writer http.ResponseWriter, request *http.Request) {
		// Only fixed text goes back, whatever the request says.
		switch request.Method + " " + request.URL.Path {
		case "GET /user":
			_, _ = io.WriteString(writer, "user")
		case "GET /repos":
			_, _ = io.WriteString(writer, "repos")
		}
	})

	for _, step := range []struct{ request, want string }{
		{"GET /user HTTP/1.1\r\nHost: " + extraName + "\r\n\r\n", "200  false user<nil>"},
		{"GET /repos HTTP/1.1\r\nHost: API.example.com:443\r\n\r\n", "200  false repos<nil>"},
		{
			"GET /user HTTP/1.1\r\nHost: " + egress.ModelName + "\r\n\r\n",
			"400  true the request has to be for " + extraName + "\n<nil>",
		},
	} {
		client.send(step.request)

		if got := client.receive(t); got != step.want {
			t.Errorf("%q: got %q, want %q", step.request, got, step.want)
		}
	}
}

// The end of the workload ends a request that still waits, and Run returns only
// once the handler has.
func TestExtraHostEnds(t *testing.T) {
	t.Parallel()

	arrived, returned := make(chan struct{}), make(chan struct{})

	client, end := startExtra(t, func(_ http.ResponseWriter, request *http.Request) {
		close(arrived)
		<-request.Context().Done()
		close(returned)
	})

	client.send("GET / HTTP/1.1\r\nHost: " + extraName + "\r\n\r\n")
	<-arrived
	end()

	select {
	case <-returned:
	default:
		t.Error("the proxy ended before the handler returned")
	}
}

// A handler that takes the connection over keeps it until it returns.
func TestExtraHostTakenOver(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	client, _ := startExtra(t, func(writer http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(writer).Hijack()
		if err != nil {
			return
		}

		<-release

		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 4\r\n\r\nmine")
	})

	client.send("GET / HTTP/1.1\r\nHost: " + extraName + "\r\n\r\n")
	// The server is done with the connection at once, and the handler isn't.
	time.AfterFunc(100*time.Millisecond, func() { close(release) })

	if got := client.receive(t); got != "200  false mine<nil>" {
		t.Errorf("got %q", got)
	}
}

func TestExtraHostRefused(t *testing.T) {
	t.Parallel()

	answer := http.NotFoundHandler()

	for name, test := range map[string]struct {
		extra       map[string]http.Handler
		tokenHosts  []string
		certificate []string
	}{
		"the model's name": {map[string]http.Handler{egress.ModelName: answer}, nil, nil},
		"a token host": {
			map[string]http.Handler{egress.AgyOAuthHost: answer},
			[]string{egress.AgyOAuthHost},
			[]string{egress.AgyOAuthHost},
		},
		"no handler":       {map[string]http.Handler{extraName: nil}, nil, []string{extraName}},
		"a name not in CA": {map[string]http.Handler{extraName: answer}, nil, nil},
	} {
		authority, _ := newCA(t, test.certificate...)

		_, err := llmproxy.New(authority, link(echo), test.extra, test.tokenHosts...)
		if err == nil {
			t.Errorf("%s: New took it", name)
		}
	}
}
