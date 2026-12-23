// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream_test

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	ok      = "HTTP/1.1 200 OK\r\n"
	chunked = ok + "Transfer-Encoding: chunked\r\n\r\n2\r\nhi\r\n"
	whole   = ok + "Content-Length: 2\r\n\r\nhi"
)

// play is the provider's side of one connection.
type play func(conn net.Conn, reader *bufio.Reader)

// provider is a TLS recorder that answers in memory, so time in it is virtual.
func provider(t *testing.T, script play) *llmupstream.Client {
	t.Helper()

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"api.anthropic.com"},
		NotBefore: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
		IsCA:      true, BasicConstraintsValid: true,
	}
	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, derErr := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	certificate, parseErr := x509.ParseCertificate(der)

	if err := errors.Join(keyErr, derErr, parseErr); err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(certificate)

	config := &tls.Config{
		MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}

	return llmupstream.New(func(context.Context, string, string) (net.Conn, error) {
		near, far := net.Pipe()

		go func() {
			conn := tls.Server(far, config)
			if conn.Handshake() == nil {
				script(conn, bufio.NewReader(conn))
			}

			_ = far.Close()
		}()

		return near, nil
	}, roots)
}

// answer reads one request and writes the reply to it.
func answer(reply string) play {
	return func(conn net.Conn, reader *bufio.Reader) {
		if request, err := http.ReadRequest(reader); err == nil {
			_, _ = io.Copy(io.Discard, request.Body)
			_, _ = io.WriteString(conn, reply)
		}
	}
}

func model() port.ModelRequest {
	return port.ModelRequest{Method: "POST", Target: "/v1/messages?beta=true"}
}

// fetch sends one request and reads the whole answer.
func fetch(
	ctx context.Context, client *llmupstream.Client, request port.ModelRequest,
) (port.ModelResponse, string, error) {
	response, err := client.Send(ctx, request)
	if err != nil {
		return response, "", err
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)

	return response, string(body), err
}

func TestBytesOnTheWire(t *testing.T) {
	t.Parallel()

	const want = "POST /v1/messages?beta=true HTTP/1.1\r\nHost: api.anthropic.com\r\n" +
		"x-ZULU: 1\r\nContent-Length: 4\r\nanthropic-beta: b\r\nanthropic-beta: a\r\n\r\nbody"

	recorded := make(chan string, 1)
	client := provider(t, func(conn net.Conn, reader *bufio.Reader) {
		got := make([]byte, len(want))
		_, _ = io.ReadFull(reader, got)
		recorded <- string(got)

		_, _ = io.WriteString(conn, whole)
	})

	request := model()
	request.Body = []byte("body")
	request.Header = []port.HeaderField{
		{"Host", "llm.afakt.internal"}, {"x-ZULU", "1"}, {"Transfer-Encoding", "chunked"},
		{"Afakt-Profile", "p"}, {"anthropic-beta", "b"}, {"anthropic-beta", "a"},
	}

	if _, _, err := fetch(t.Context(), client, request); err != nil {
		t.Fatal(err)
	}

	if got := <-recorded; got != want {
		t.Errorf("sent %q", got)
	}

	request.Header = []port.HeaderField{{"x", "1\r\nHost: elsewhere"}}
	if _, err := client.Send(t.Context(), request); err == nil {
		t.Error("sent a header value that holds a line break")
	}
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	const dropped = "Set-Cookie: a=b\r\nConnection: X-Hop\r\nX-Hop: 1\r\n"

	for name, test := range map[string]struct {
		reply string
		fails bool
	}{
		"informational first": {"HTTP/1.1 100 Continue\r\n\r\n" + whole, false},
		"trailers":            {chunked + "0\r\nX-Trailer: t\r\n\r\n", false},
		"headers":             {ok + dropped + "Anthropic-Ratelimit-Remaining: 9\r\nContent-Length: 2\r\n\r\nhi", false},
		"redirect":            {"HTTP/1.1 307 Away\r\nLocation: https://e.test/\r\nContent-Length: 0\r\n\r\n", true},
		"protocol switch":     {"HTTP/1.1 101 Switching Protocols\r\n\r\n", true},
		"cut chunks":          {chunked, true},
		"cut length":          {ok + "Content-Length: 9\r\n\r\nhi", true},
		"no framing":          {ok + "\r\nhi", true},
		"endless head":        {ok + strings.Repeat("A: b\r\n", 1<<18), true},
	} {
		response, body, err := fetch(t.Context(), provider(t, answer(test.reply)), model())
		if (err != nil) != test.fails || (!test.fails && body != "hi") {
			t.Errorf("%s: body %q, error %v", name, body, err)
		}

		header := http.Header(response.Header)
		if header.Get("Set-Cookie")+header.Get("Connection")+header.Get("X-Hop")+header.Get("X-Trailer") != "" ||
			(name == "headers" && header.Get("Anthropic-Ratelimit-Remaining") != "9") {
			t.Errorf("%s: header %v", name, header)
		}
	}
}

// Each piece reaches the caller before the provider writes the next one.
func TestSlowPieces(t *testing.T) {
	t.Parallel()

	next := make(chan struct{})
	client := provider(t, func(conn net.Conn, reader *bufio.Reader) {
		answer(chunked)(conn, reader)
		<-next

		_, _ = io.WriteString(conn, "3\r\nyou\r\n0\r\n\r\n")
	})

	response, err := client.Send(t.Context(), model())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	piece := make([]byte, 16)
	if n, err := response.Body.Read(piece); err != nil || string(piece[:n]) != "hi" {
		t.Fatalf("first piece %q, error %v", piece[:n], err)
	}

	close(next)

	if rest, err := io.ReadAll(response.Body); err != nil || string(rest) != "you" {
		t.Errorf("rest %q, error %v", rest, err)
	}
}

// A request that can't finish ends when its time is up, or within a second of
// the end of its context, whichever call it's blocked in.
func TestBlocked(t *testing.T) {
	t.Parallel()

	stall := func(reply string) play {
		return func(conn net.Conn, reader *bufio.Reader) {
			answer(reply)(conn, reader)

			_, _ = reader.ReadByte()
		}
	}
	deaf := func(net.Conn, *bufio.Reader) { time.Sleep(time.Hour) }

	for name, test := range map[string]struct {
		script play
		limit  time.Duration
	}{
		"dialing": {nil, 10 * time.Minute},
		"writing": {deaf, 10 * time.Minute},
		"headers": {stall(""), 10 * time.Minute},
		"body":    {stall(chunked), 5 * time.Minute},
	} {
		for _, cancelled := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				client := provider(t, test.script)
				if test.script == nil {
					client = llmupstream.New(func(ctx context.Context, _, _ string) (net.Conn, error) {
						<-ctx.Done()

						return nil, ctx.Err()
					}, nil)
				}

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				want := test.limit
				if cancelled {
					want = time.Minute

					time.AfterFunc(want, cancel)
				}

				start := time.Now()
				_, _, err := fetch(ctx, client, model())

				if took := time.Since(start); err == nil || took < want || took > want+time.Second {
					t.Errorf("%s, cancelled %v: took %v, error %v", name, cancelled, took, err)
				}

				time.Sleep(time.Hour)
			})
		}
	}
}
