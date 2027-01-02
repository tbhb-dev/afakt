// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmproxy"
)

const (
	line  = "POST /v1/messages HTTP/1.1\r\nhost: llm.afakt.internal\r\n"
	plain = line + "Content-Length: 2\r\n\r\nhi"
	// The codes of the refusals for a server that gave no answer.
	silentCode, awayCode = "server-hung", "server-unavailable"
)

// link is a fake of the link to the server. It returns the body of an answer.
type link func(ctx context.Context, message io.Reader) (io.Reader, error)

func (l link) Send(
	ctx context.Context, _ string, message io.Reader,
) (models.ModelResponse, io.ReadCloser, error) {
	body, err := l(ctx, message)
	if err != nil {
		return models.ModelResponse{}, nil, err
	}

	response := models.ModelResponse{Status: http.StatusOK, Header: map[string][]string{}}

	return response, io.NopCloser(body), nil
}

// echo answers with the request as the server got it.
func echo(_ context.Context, message io.Reader) (io.Reader, error) {
	all, err := io.ReadAll(message)

	return strings.NewReader(string(all)), err
}

type agent struct {
	net.Conn

	answers *bufio.Reader
}

// connect serves one end of a connection and returns the agent's end.
func connect(t *testing.T, server link) agent {
	t.Helper()

	near, far := net.Pipe()
	go llmproxy.Serve(context.Background(), far, server)

	t.Cleanup(func() { _ = near.Close() })

	return agent{Conn: near, answers: bufio.NewReader(near)}
}

func (a agent) send(text string) {
	go func() { _, _ = io.WriteString(a.Conn, text) }()
}

// receive reads one answer and puts it in one line: the status, afakt's code,
// whether the connection closes, the body, and the error that ended it.
func (a agent) receive(t *testing.T) string {
	t.Helper()

	response, err := http.ReadResponse(a.answers, nil)
	if err != nil || response == nil || response.Body == nil {
		t.Fatal(err)

		return ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	code := response.Header.Get("Afakt-Llm-Gateway-Error")

	checkRetry(t, code, response.Header)

	if noAnswer(code) {
		checkEnd(t, a.answers, response.Header, string(body))
	}

	return fmt.Sprintf("%d %s %t %s%v", response.StatusCode, code, response.Close, body, err)
}

// noAnswer says whether a refusal is for a server that gave no answer.
func noAnswer(code string) bool { return code == silentCode || code == awayCode }

// checkRetry says that only a request without an answer of the server says when to send it again.
func checkRetry(t *testing.T, code string, headers http.Header) {
	t.Helper()

	want := ""
	if noAnswer(code) {
		want = "5"
	}

	if headers.Get("Retry-After") != want || headers.Get("X-Should-Retry") != "" {
		t.Errorf("%s: %v", code, headers)
	}
}

// checkEnd says that nothing follows the body of a refusal for the server's silence or absence.
func checkEnd(t *testing.T, reader *bufio.Reader, headers http.Header, body string) {
	t.Helper()

	_, err := reader.ReadByte()
	if !strings.HasSuffix(body, "}}\n") || err != io.EOF ||
		headers.Get("Content-Type") != "application/json" {
		t.Errorf("refusal: %q, %v, read after body: %v", body, headers, err)
	}
}

func TestRequest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client := connect(t, echo)

		client.send(line + "X-b: 1\r\nConnection: keep-alive\r\nKeep-Alive: 5\r\nTE: gzip\r\n" +
			"Expect: 100-continue\r\nx-A: 2\r\nContent-Length: 2\r\n\r\n")

		interim := client.receive(t)

		client.send("hi")

		got := client.receive(t)

		want := "200  false " + line + "X-b: 1\r\nx-A: 2\r\nContent-Length: 2\r\n\r\nhi<nil>"
		if interim != "100  false <nil>" || got != want {
			t.Errorf("%q, then %q", interim, got)
		}

		// The same connection takes another, with its chunks written anew.
		chunked := line + "Transfer-Encoding: chunked\r\n\r\n"
		client.send(chunked + "1;x=y\r\nh\r\n1\r\ni\r\n0\r\n\r\n")

		got = client.receive(t)
		if got != "200  false "+chunked+"2\r\nhi\r\n0\r\n\r\n<nil>" {
			t.Errorf("chunked: %q", got)
		}

		large := line + "Content-Length: " + strconv.Itoa(32<<20) + "\r\n\r\n" +
			strings.Repeat("a", 32<<20)
		client.send(large)

		got = client.receive(t)
		if got != "200  false "+large+"<nil>" {
			t.Errorf("32 MiB: %d bytes", len(got))
		}
	})
}

// headed is a link whose answer has headers of its own.
type headed map[string][]string

func (h headed) Send(
	_ context.Context, _ string, message io.Reader,
) (models.ModelResponse, io.ReadCloser, error) {
	_, err := io.Copy(io.Discard, message)

	return models.ModelResponse{Status: http.StatusOK, Header: h},
		io.NopCloser(strings.NewReader("theirs")), err
}

// An answer keeps every header and value of the server's answer, and gets no other one.
func TestAnswerHeaders(t *testing.T) {
	t.Parallel()

	near, far := net.Pipe()
	sent := headed{"Content-Length": {"6"}, "Set-Cookie": {"c=d", "a=b"}}

	go llmproxy.Serve(context.Background(), far, sent)

	t.Cleanup(func() { _ = near.Close() })

	client := agent{Conn: near, answers: bufio.NewReader(near)}
	client.send(plain)

	response, err := http.ReadResponse(client.answers, nil)
	if err != nil || response == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	want := http.Header{"Content-Length": {"6"}, "Set-Cookie": {"c=d", "a=b"}}

	if err != nil || string(body) != "theirs" ||
		!maps.EqualFunc(response.Header, want, slices.Equal) {
		t.Errorf("got %v %q, %v", response.Header, body, err)
	}
}

func TestStream(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for _, end := range []error{nil, io.ErrClosedPipe} {
			body, server := io.Pipe()
			slow := func(_ context.Context, sent io.Reader) (io.Reader, error) {
				_, _ = io.Copy(io.Discard, sent)

				return body, nil
			}
			client := connect(t, slow)

			go func() {
				for range 10 {
					time.Sleep(time.Minute)

					_, _ = io.WriteString(server, "piece")
				}

				_ = server.CloseWithError(end)
			}()

			client.send(plain)

			start := time.Now()

			response, err := http.ReadResponse(client.answers, nil)
			if err != nil || response == nil {
				t.Fatal(err)
			}

			defer func() { _ = response.Body.Close() }()

			_, err = io.ReadFull(response.Body, make([]byte, len("piece")))
			waited := time.Since(start)

			rest, cut := io.ReadAll(response.Body)
			clean, whole := cut == nil, end == nil

			if err != nil || waited != time.Minute || len(rest) != 45 || whole != clean {
				t.Errorf("end %v: first after %s, %d more, %v", end, waited, len(rest), cut)
			}
		}
	})
}

func TestAgentGone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for _, answered := range []bool{false, true} {
			ended := make(chan struct{})
			server := func(ctx context.Context, message io.Reader) (io.Reader, error) {
				_, _ = io.Copy(io.Discard, message)
				body, sink := io.Pipe()

				context.AfterFunc(ctx, func() {
					_ = sink.CloseWithError(ctx.Err())

					close(ended)
				})

				if !answered {
					<-ctx.Done()

					return nil, ctx.Err()
				}

				return body, nil
			}

			client := connect(t, server)

			client.send(plain)
			synctest.Wait()

			if answered {
				_, _ = client.answers.Peek(1) // The head, of an answer with no end.
			}

			_ = client.Close()

			<-ended
		}
	})
}

func TestRefusals(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		down := func(context.Context, io.Reader) (io.Reader, error) {
			return nil, models.ErrModelServerUnreachable
		}

		// The link wraps the error, and the proxy has to see through that.
		hung := func(context.Context, io.Reader) (io.Reader, error) {
			return nil, fmt.Errorf("send to the server: %w", models.ErrModelServerHung)
		}

		for _, test := range []struct {
			request, code, detail string
			status                int
			server                link
		}{
			{
				plain, awayCode,
				"the afakt server can't be reached or doesn't answer. The request can be sent again",
				503, down,
			},
			{
				plain, silentCode,
				"the afakt server stopped answering. The request can be sent again", 504, hung,
			},
			{line + "Upgrade: websocket\r\n\r\n", "upgrade-refused", "", 426, echo},
			{"GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", "ambiguous-authority", "", 400, echo},
			{"GET http://x/ HTTP/1.1\r\n\r\n", "invalid-request", "", 400, echo},
			{line + "Transfer-Encoding: chunked\r\n\r\nzz\r\n", "invalid-request", "", 400, echo},
			{line + "X: " + strings.Repeat("a", 64<<10), "head-too-large", "", 431, echo},
		} {
			client := connect(t, test.server)
			client.send(test.request)

			got := client.receive(t)
			head := fmt.Sprintf("%d %s true ", test.status, test.code)
			message := `"message":"afakt LLM gateway: ` + test.code + ": " + test.detail

			if test.detail != "" {
				message += `"}`
			}

			if !strings.HasPrefix(got, head) || !strings.Contains(got, message) {
				t.Errorf("%s: %s", test.code, got)
			}
		}
	})
}
