// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llm"
)

// rebuilt returns what Rebuild should make of a harness's request: its lines in their
// order and case, with the placeholder of each credential line swapped for the token.
func rebuilt(method, target, body string, lines ...string) llm.ModelRequest {
	want := llm.ModelRequest{Method: method, Target: target, Header: nil, Body: []byte(body)}

	for _, line := range lines {
		name, value, _ := strings.Cut(line, ": ")
		if value == placeholder {
			value = "Bearer " + token
		}

		want.Header = append(want.Header, llm.HeaderField{Name: name, Value: value})
	}

	return want
}

// recorded returns what Rebuild should make of the request in file.
func recorded(file []byte, method, target, body string) llm.ModelRequest {
	text := strings.ReplaceAll(strings.TrimSuffix(string(file), "\n"), "\n", "\r\n")
	text = strings.ReplaceAll(text, "\r\r\n", "\r\n")
	head, _, _ := strings.Cut(text, "\r\n\r\n")
	_, lines, _ := strings.Cut(head, "\r\n")

	// A harness's own connection is not the provider's, so its line goes.
	lines = strings.ReplaceAll(lines, "Connection: keep-alive\r\n", "")
	lines = strings.ReplaceAll(lines, "\r\nConnection: keep-alive", "")

	return rebuilt(method, target, body, strings.Split(lines, "\r\n")...)
}

// The requests that real harnesses sent, and the shapes that they can take, come out as
// their lines say: no line, value, or byte of the body changes, except for the placeholder
// of the credential. The first one is from Claude Code 2.1.346 and the second one from
// agy 1.6.4, each with a made-up session and folder.
func TestRebuildRecordedRequests(t *testing.T) {
	t.Parallel()

	claude, err := os.ReadFile("testdata/claude-code.http")
	if err != nil {
		t.Fatal(err)
	}

	agy, err := os.ReadFile("testdata/agy.http")
	if err != nil {
		t.Fatal(err)
	}

	claudeText := strings.ReplaceAll(string(claude), "\r\n", "\n")
	_, claudeBody, _ := strings.Cut(claudeText, "\n\n")
	_, agyBody, _ := strings.Cut(string(agy), "\n\n")

	const lowerHost = "x-B: 2\r\nHost: llm.afakt.internal\r\nX-a: 1\r\n"

	for name, test := range map[string]struct {
		message string
		want    llm.ModelRequest
	}{
		"claude code": {string(claude), recorded(claude, "POST", "/v1/messages?beta=true", claudeBody)},
		"agy": {
			strings.ReplaceAll(strings.TrimSuffix(string(agy), "\n"), "\n", "\r\n"),
			recorded(agy, "POST", "/v1internal:streamGenerateContent?alt=sse", strings.TrimSuffix(agyBody, "\n")),
		},
		"no body": {
			"HEAD / HTTP/1.1\r\n" + lowerHost + "\r\n",
			rebuilt("HEAD", "/", "", "x-B: 2", "Host: llm.afakt.internal", "X-a: 1"),
		},
		"escaped get": {
			"GET //v1/any%2Froute?x=1 HTTP/1.1\r\n" + lowerHost + "Authorization: Bearer placeholder\r\n\r\n",
			rebuilt("GET", "//v1/any%2Froute?x=1", "", "x-B: 2", "Host: llm.afakt.internal", "X-a: 1",
				"Authorization: Bearer placeholder"),
		},
		"delete with a body": {
			"DELETE /v1/files/a HTTP/1.1\r\n" + lowerHost + "X-Api-Key: their-own\r\ncontent-length: 2\r\n\r\n{}",
			rebuilt("DELETE", "/v1/files/a", "{}", "x-B: 2", "Host: llm.afakt.internal", "X-a: 1",
				"X-Api-Key: their-own", "content-length: 2"),
		},
		"accept encoding": {
			"POST /v1/messages HTTP/1.1\r\nHost: llm.afakt.internal\r\nAccept-Encoding: gzip, br\r\n" +
				"Accept-Encoding: zstd\r\nContent-Length: 2\r\n\r\n{}",
			rebuilt("POST", "/v1/messages", "{}", "Host: llm.afakt.internal", "Accept-Encoding: gzip, br",
				"Accept-Encoding: zstd", "Content-Length: 2"),
		},
	} {
		got, err := llmgateway.Rebuild(strings.NewReader(test.message), given, unlimited)
		if err != nil || !requestsEqual(got, test.want) {
			t.Errorf("%s: got %+v, %v\nwant %+v", name, got.Header, err, test.want.Header)
		}
	}
}

func requestsEqual(got, want llm.ModelRequest) bool {
	if got.Method != want.Method || got.Target != want.Target ||
		string(got.Body) != string(want.Body) ||
		len(got.Header) != len(want.Header) {
		return false
	}

	for index := range got.Header {
		if got.Header[index] != want.Header[index] {
			return false
		}
	}

	return true
}

// gated is an answer whose second part waits for the first to be read.
type gated struct {
	parts [2]string
	next  <-chan struct{}
	read  int
}

func (g *gated) Read(into []byte) (int, error) {
	if g.read == 1 {
		select {
		case <-g.next:
		case <-time.After(20 * time.Second):
			return 0, io.ErrNoProgress
		}
	}

	if g.read == 2 {
		return 0, io.EOF
	}

	n := copy(into, g.parts[g.read])
	g.read++

	return n, nil
}

// compressed has "one " and "two" for each coding, as a compressor flushes them.
func compressed() map[string][2]string {
	return map[string][2]string{
		"": {"one ", "two"},
		"gzip": {
			"\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\xca\xcfKU\x00\x00\x00\x00\xff\xff",
			"+)\xcf\x07\x00/\x89\x07\xcd\x07\x00\x00\x00",
		},
		"br":   {"\x8b\x01\x80one ", "\x10\x00\x08two\x03"},
		"zstd": {"\x28\xb5\x2f\xfd\x00X\x20\x00\x00one ", "\x19\x00\x00two"},
	}
}

// forwardTo sends message through a forwarder in front of upstream, and returns what the
// harness gets, once its head has come.
func forwardTo(t *testing.T, upstream provider, method string) *http.Response {
	t.Helper()

	forwarder := llmgateway.NewForwarder(upstream, slog.New(slog.DiscardHandler), ignoreTimeout)
	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, r *http.Request) {
			forwarder.Forward(r.Context(), writer, strings.NewReader(harness()), token, binding())
		}),
	)

	t.Cleanup(server.Close)

	request, err := http.NewRequestWithContext(t.Context(), method, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	// The test reads the bytes as they come, not what a transport unpacks.
	// A transport also follows no redirect.
	transport := new(http.Transport)
	transport.DisableCompression = true

	response, err := transport.RoundTrip(request)
	if response == nil {
		t.Fatal(err)

		return new(http.Response)
	}

	return response
}

// The harness gets the provider's answer as it was: status, each value of a header in
// its order, the length of a HEAD answer with no body, and the body.
func TestRelayAnswers(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		method, body string
		status       int
		header       http.Header
	}{
		"unauthorized": {
			"POST", "theirs", http.StatusUnauthorized,
			http.Header{lengthName: {"6"}, "Set-Cookie": {"a=b"}},
		},
		"no body": {
			"HEAD", "", http.StatusNotFound,
			http.Header{lengthName: {"9"}, "X-Two": {"2"}, "X-One": {"1"}},
		},
		"redirect": {
			"GET", "", http.StatusTemporaryRedirect,
			http.Header{lengthName: {"0"}, "Location": {"https://elsewhere.test/"}},
		},
		"cookies in order": {
			"DELETE", "", http.StatusNoContent,
			http.Header{"Set-Cookie": {"c=d", "a=b"}, "Afakt-Any": {"1"}},
		},
	} {
		upstream := provider(
			func(context.Context, llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
				return llm.ModelResponse{Status: test.status, Header: test.header.Clone()},
					io.NopCloser(strings.NewReader(test.body)), nil
			},
		)

		response := forwardTo(t, upstream, test.method)
		got, err := io.ReadAll(response.Body)
		_ = response.Body.Close()

		if err != nil || response.StatusCode != test.status || string(got) != test.body {
			t.Errorf("%s: %d %q, %v", name, response.StatusCode, got, err)
		}

		for key, values := range test.header {
			if key == lengthName {
				continue // Go's server decides what it says.
			}

			if have := response.Header.Values(
				key,
			); strings.Join(
				have,
				"|",
			) != strings.Join(
				values,
				"|",
			) {
				t.Errorf("%s: %s is %q, want %q", name, key, have, values)
			}
		}
	}
}

// A compressed answer reaches the harness with its bytes and its Content-Encoding, and
// the second part of it only goes out once the first part has arrived.
func TestRelayCompressedAnswers(t *testing.T) {
	t.Parallel()

	for coding, parts := range compressed() {
		next := make(chan struct{})
		header := http.Header{}

		if coding != "" {
			header.Set("Content-Encoding", coding)
		}

		upstream := provider(
			func(context.Context, llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
				return llm.ModelResponse{Status: http.StatusOK, Header: header.Clone()},
					io.NopCloser(&gated{parts: parts, next: next, read: 0}), nil
			},
		)

		response := forwardTo(t, upstream, http.MethodPost)
		first := make([]byte, len(parts[0]))
		_, firstErr := io.ReadFull(response.Body, first)

		close(next)

		rest, restErr := io.ReadAll(response.Body)
		_ = response.Body.Close()

		if firstErr != nil || restErr != nil || string(first)+string(rest) != parts[0]+parts[1] ||
			response.Header.Get("Content-Encoding") != coding {
			t.Errorf(
				"%q: got %q and %q with %v, %v %v",
				coding,
				first,
				rest,
				response.Header,
				firstErr,
				restErr,
			)
		}
	}
}
