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
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/domain/llm"
)

const (
	okLine  = "HTTP/1.1 200 OK\r\n"
	chunked = okLine + "Transfer-Encoding: chunked\r\n\r\n2\r\nhi\r\n"
	whole   = okLine + "Content-Length: 2\r\n\r\nhi"
)

// play is the provider's side of one connection.
type play func(conn net.Conn, reader *bufio.Reader)

// provider is a TLS recorder that answers in memory, so time in it is virtual.
func provider(t *testing.T, script play) *llmupstream.Client {
	t.Helper()

	client, _ := countedProvider(t, script)

	return client
}

// countedProvider is provider, and also returns how many connections the client has opened.
func countedProvider(t *testing.T, script play) (*llmupstream.Client, *atomic.Int32) {
	t.Helper()

	dials := new(atomic.Int32)

	template := &x509.Certificate{ //nolint:exhaustruct_v5 // The rest is unused.
		DNSNames: []string{
			"api.anthropic.com", "chatgpt.com",
			"daily-cloudcode-pa.googleapis.com", "www.googleapis.com",
		},
		NotBefore: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC),
		IsCA:      true, BasicConstraintsValid: true,
	}
	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, derErr := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	certificate, parseErr := x509.ParseCertificate(der)

	err := errors.Join(keyErr, derErr, parseErr)
	if err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(certificate)

	//nolint:exhaustruct_v5 // The rest is unused.
	config := &tls.Config{
		MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}

	client := llmupstream.New(
		llmupstream.Options{
			Roots: roots,
			Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
				dials.Add(1)

				near, far := net.Pipe()

				go func() {
					conn := tls.Server(far, config)
					if conn.HandshakeContext(context.WithoutCancel(ctx)) == nil {
						script(conn, bufio.NewReader(conn))
					}

					_ = far.Close()
				}()

				return near, nil
			},
		},
	)

	return client, dials
}

// answer reads one request and writes the reply to it.
func answer(reply string) play {
	return func(conn net.Conn, reader *bufio.Reader) {
		request, err := http.ReadRequest(reader)
		if err == nil {
			_, _ = io.Copy(io.Discard, request.Body)
			_, _ = io.WriteString(conn, reply)
		}
	}
}

func scope() llm.ModelScope {
	return llm.ModelScope{
		WorkloadID: "workload", SecretID: "secret", SecretVersion: 1, Host: "api.anthropic.com",
	}
}

func model() llm.ModelRequest {
	return llm.ModelRequest{
		Method: "POST", Target: "/v1/messages?beta=true", Body: nil,
		Header: []llm.HeaderField{{Name: "Host", Value: "llm.afakt.internal"}},
	}
}

// fetch sends one request and reads the whole answer.
func fetch(
	ctx context.Context, client *llmupstream.Client,
	binding llm.ModelScope, request llm.ModelRequest,
) (llm.ModelResponse, string, error) {
	response, answer, err := client.Send(ctx, binding, request)
	if err != nil {
		return response, "", err //nolint:wrapcheck // The test reads it.
	}

	defer func() { _ = answer.Close() }()

	body, err := io.ReadAll(answer)

	return response, string(body), err
}

func TestBytesOnTheWire(t *testing.T) {
	t.Parallel()

	const want = "PUT //v1%2Fany?x=1 HTTP/1.1\r\nx-ZULU: 1\r\nhost: api.anthropic.com\r\n" +
		"Content-Length: 4\r\nAfakt-Any: p\r\nanthropic-beta: b\r\nanthropic-beta: a\r\n\r\nbody"

	client := provider(t, func(conn net.Conn, reader *bufio.Reader) {
		got := make([]byte, len(want))

		_, _ = io.ReadFull(reader, got)
		if string(got) != want {
			t.Errorf("sent %q", got)
		}

		_, _ = io.WriteString(conn, whole)
	})

	//nolint:exhaustruct_v5 // The header comes next.
	request := llm.ModelRequest{Method: "PUT", Target: "//v1%2Fany?x=1", Body: []byte("body")}

	lines := "x-ZULU: 1,host: llm.afakt.internal,Transfer-Encoding: chunked,Afakt-Any: p," +
		"anthropic-beta: b,anthropic-beta: a"
	for line := range strings.SplitSeq(lines, ",") {
		name, value, _ := strings.Cut(line, ": ")
		request.Header = append(request.Header, llm.HeaderField{Name: name, Value: value})
	}

	_, _, err := fetch(t.Context(), client, scope(), request)
	if err != nil {
		t.Fatal(err)
	}

	named := model().Header[0]
	length := llm.HeaderField{Name: "content-length", Value: "4"}

	for name, header := range map[string][]llm.HeaderField{
		"a line break": {named, length, {Name: "x", Value: "1\r\nHost: elsewhere"}},
		"no host":      {length},
		"two hosts":    {named, length, named},
		"two lengths":  {named, length, length},
		"no length":    {named},
	} {
		request.Header = header

		_, _, err = client.Send(t.Context(), scope(), request)
		if err == nil {
			t.Errorf("sent a request with %s", name)
		}
	}
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	const limits = cookieLine + "Connection: close\r\nAnthropic-Ratelimit-Remaining: 9\r\n"

	away := strings.Replace(whole, "200 OK\r\n", "307 Go\r\nLocation: https://e.test\r\n"+limits, 1)

	for name, test := range map[string]struct {
		reply string
		fails bool
	}{
		"informational first": {"HTTP/1.1 100 Continue\r\n\r\n" + whole, false},
		"trailers":            {chunked + "0\r\nX-Trailer: t\r\n\r\n", false},
		"headers":             {okLine + limits + "Content-Length: 2\r\n\r\nhi", false},
		"redirect":            {away, false},
		"protocol switch":     {"HTTP/1.1 101 Switching Protocols\r\n\r\n", true},
		"cut chunks":          {chunked, true},
		"cut length":          {okLine + "Content-Length: 9\r\n\r\nhi", true},
		"no framing":          {okLine + "\r\nhi", true},
		"endless head":        {okLine + strings.Repeat("A: b\r\n", 1<<18), true},
	} {
		response, body, err := fetch(t.Context(), provider(t, answer(test.reply)), scope(), model())
		if (err != nil) != test.fails || (!test.fails && body != "hi") {
			t.Errorf("%s: body %q, error %v", name, body, err)
		}

		header := http.Header(response.Header)

		limited := strings.Contains(test.reply, "Ratelimit")
		if header.Get("Connection")+header.Get("X-Trailer") != "" ||
			limited != (header.Get("Set-Cookie") == cookie) ||
			strings.Contains(test.reply, "Location") != (header.Get("Location") != "") ||
			limited != (header.Get("Anthropic-Ratelimit-Remaining") == "9") {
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

	_, answer, err := client.Send(t.Context(), scope(), model())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = answer.Close() }()

	piece := make([]byte, len("hi"))

	_, err = io.ReadFull(answer, piece)
	if err != nil || string(piece) != "hi" {
		t.Fatalf("first piece %q, error %v", piece, err)
	}

	close(next)

	rest, err := io.ReadAll(answer)
	if err != nil || string(rest) != "you" {
		t.Errorf("rest %q, error %v", rest, err)
	}
}

// stuck is a dial that only the end of its context stops.
func stuck(ctx context.Context, _, _ string) (net.Conn, error) {
	<-ctx.Done()

	return nil, ctx.Err() //nolint:wrapcheck // The test reads it.
}

// An exchange stops on caller cancellation in every phase. Once the head
// arrives, a silent body also stops at its own limit.
//
//nolint:gocognit // Each state runs with and without the cancel.
func TestBlocked(t *testing.T) {
	t.Parallel()

	stall := func(reply string) play {
		return func(conn net.Conn, reader *bufio.Reader) {
			answer(reply)(conn, reader)

			_, _ = reader.ReadByte()
		}
	}

	for name, test := range map[string]struct {
		script play
		limit  time.Duration
	}{
		"dialing": {nil, 0},
		"writing": {func(net.Conn, *bufio.Reader) { time.Sleep(time.Hour) }, 0},
		"headers": {stall(""), 0},
		"body":    {stall(chunked), 5 * time.Minute},
	} {
		for _, cancelled := range []bool{false, true} {
			if !cancelled && test.limit == 0 {
				continue
			}

			synctest.Test(t, func(t *testing.T) {
				client := llmupstream.New(llmupstream.Options{Dial: stuck, Roots: nil})
				if test.script != nil {
					client = provider(t, test.script)
				}

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				want := test.limit
				if cancelled {
					want = time.Minute

					time.AfterFunc(want, cancel)
				}

				start := time.Now()
				_, _, err := fetch(ctx, client, scope(), model())

				if took := time.Since(start); err == nil || took < want || took > want+time.Second {
					t.Errorf("%s, cancelled %v: took %v, error %v", name, cancelled, took, err)
				}

				time.Sleep(time.Hour)
			})
		}
	}
}

func TestConnectionReuse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var connections atomic.Int32

		client := provider(t, func(conn net.Conn, reader *bufio.Reader) {
			connections.Add(1)

			for range 2 {
				answer(whole)(conn, reader)
			}
		})

		first := scope()
		other := first
		other.WorkloadID = "other"
		revised := first
		revised.SecretVersion++
		secret := first
		secret.SecretID = "other"
		// Only the provider differs from first, which has an idle connection by then.
		elsewhere := first
		elsewhere.Host = "chatgpt.com"
		agyAPI, agyInfo := first, first
		agyAPI.Host, agyInfo.Host = "daily-cloudcode-pa.googleapis.com", "www.googleapis.com"

		for _, test := range []struct {
			scope llm.ModelScope
			want  int32
		}{
			{first, 1},
			{other, 2},
			{first, 2},
			{first, 3},
			{elsewhere, 4},
			{agyAPI, 5},
			{agyInfo, 6},
			{revised, 7},
			{secret, 8},
		} {
			_, got, err := fetch(t.Context(), client, test.scope, model())

			synctest.Wait()

			if err != nil || got != "hi" || connections.Load() != test.want {
				t.Fatalf("scope %+v: body %q, connections %d, error %v",
					test.scope, got, connections.Load(), err)
			}
		}

		time.Sleep(time.Minute) // All idle connections expire.
	})
}

func TestNoRetryAfterWrite(t *testing.T) {
	t.Parallel()

	var connections atomic.Int32

	client := provider(t, func(conn net.Conn, reader *bufio.Reader) {
		connections.Add(1)
		answer(whole)(conn, reader)
		_, _ = reader.ReadByte()
	})

	_, _, err := fetch(t.Context(), client, scope(), model())
	if err != nil {
		t.Fatal(err)
	}

	// The peer closes after receiving bytes of this request. A second TLS
	// write is needed so the failure happens during the write of the body.
	request := model()
	request.Header = append(request.Header, llm.HeaderField{Name: "Content-Length", Value: "4"})
	request.Body = []byte("body")

	_, _, err = fetch(t.Context(), client, scope(), request)
	if err == nil || !strings.Contains(err.Error(), "write the request") ||
		connections.Load() != 1 {
		t.Fatalf("connections %d, error %v", connections.Load(), err)
	}
}
