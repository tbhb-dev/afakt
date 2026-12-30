// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	llm "go.tbhb.dev/afakt/internal/modules/models"
	llmgateway "go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

const (
	messages    = "/v1/messages?beta=true"
	host        = "Host: llm.afakt.internal\r\n"
	placeholder = "Bearer placeholder"
	credential  = "Authorization: " + placeholder + "\r\n"
	beta        = "anthropic-beta: oauth-2025-04-20\r\n"
	lengthName  = "Content-Length"
	lengthOfTwo = lengthName + ": 2\r\n"
)

// inner builds a harness's request.
func inner(method, target, fields, body string) string {
	return method + " " + target + " HTTP/1.1\r\n" + host + fields + "\r\n" + body
}

// given is the credential of a request that needs one.
func given() (llmgateway.Credential, error) {
	return llmgateway.Credential{Token: token, AccountID: "", ExpiresAt: time.Time{}}, nil
}

// unlimited has room for every body.
func unlimited(int64) error { return nil }

func post(fields, body string) string { return inner(http.MethodPost, messages, fields, body) }

func TestRebuildKeepsTheHarnessLines(t *testing.T) {
	t.Parallel()

	got, err := llmgateway.Rebuild(strings.NewReader(post(
		"User-Agent: claude-cli\r\n"+
			"x-Repeated: one\r\n"+
			"AUTHORIZATION: Bearer placeholder\r\n"+
			"X-REPEATED: two\r\n"+
			"Connection: content-length\r\n"+
			"Upgrade: websocket\r\n"+
			"Afakt-Anything: x\r\n"+
			"X-Api-Key: Bearer placeholder\r\n"+
			"authorization: Bearer placeholder-own\r\n"+
			"anthropic-beta: first, oauth-2025-04-20\r\n"+
			"content-LENGTH: 2\r\n"+
			"anthropic-beta: last\r\n"+
			"traceparent: 00-1-2-01\r\n", "{}",
	)), given, unlimited)

	want := llm.ModelRequest{
		Method: http.MethodPost, Target: messages, Body: []byte("{}"),
		Header: []llm.HeaderField{
			{Name: "Host", Value: "llm.afakt.internal"},
			{Name: "User-Agent", Value: "claude-cli"},
			{Name: "x-Repeated", Value: "one"},
			{Name: "AUTHORIZATION", Value: "Bearer " + token},
			{Name: "X-REPEATED", Value: "two"},
			{Name: "Afakt-Anything", Value: "x"},
			{Name: "X-Api-Key", Value: placeholder},
			{Name: "authorization", Value: "Bearer placeholder-own"},
			{Name: "anthropic-beta", Value: "first, oauth-2025-04-20"},
			{Name: "content-LENGTH", Value: "2"},
			{Name: "anthropic-beta", Value: "last"},
			{Name: "traceparent", Value: "00-1-2-01"},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, error %v", got, err)
	}
}

func TestRebuildReadsChunks(t *testing.T) {
	t.Parallel()

	got, err := llmgateway.Rebuild(strings.NewReader(post(
		credential+beta+"Transfer-Encoding: chunked\r\n", "1\r\n{\r\n1\r\n}\r\n0\r\n\r\n",
	)), given, unlimited)

	last := llm.HeaderField{Name: "Transfer-Encoding", Value: "chunked"}
	if err != nil || string(got.Body) != "{}" || got.Header[len(got.Header)-1] != last {
		t.Fatalf("got %+v, error %v", got, err)
	}
}

// refuse returns the refusal of a request, and searches all of it for the token.
func refuse(t *testing.T, source io.Reader) (*llmgateway.RefusalError, *httptest.ResponseRecorder) {
	t.Helper()

	got, err := llmgateway.Rebuild(source, given, unlimited)

	var refused *llmgateway.RefusalError
	if !errors.As(err, &refused) || refused == nil || !reflect.ValueOf(got).IsZero() {
		t.Fatalf("got %+v, error %v", got, err)

		return new(llmgateway.RefusalError), httptest.NewRecorder()
	}

	answer := httptest.NewRecorder()
	refused.Write(answer)

	if strings.Contains(err.Error()+answer.Body.String(), token) {
		t.Fatalf("the token is in the refusal: %v, %s", err, answer.Body)
	}

	return refused, answer
}

func TestRebuildRefuses(t *testing.T) {
	t.Parallel()

	const (
		invalid  = "invalid-request"
		tooLarge = "request-too-large"
		chunks   = "Transfer-Encoding: chunked\r\n"
	)

	good := credential + beta
	sized := good + lengthOfTwo

	for name, test := range map[string]struct {
		request, code string
		status        int
	}{
		"absolute":      {inner("POST", "https://api.anthropic.com"+messages, good, ""), invalid, 400},
		"head":          {post("X: "+strings.Repeat("x", 64<<10)+"\r\n", ""), "head-too-large", 431},
		"cut body":      {post(sized, "{"), invalid, 400},
		"extra body":    {post(sized, "{}x"), invalid, 400},
		"unframed body": {post(good, "x"), invalid, 400},
		"cut chunks":    {post(good+chunks, "2\r\n{}\r\n"), invalid, 400},
		"trailer":       {post(good+chunks, "0\r\nX: y\r\n\r\n"), invalid, 400},
		"long body":     {post(good+"Content-Length: 33554433\r\n", ""), tooLarge, 413},
		"long chunks":   {post(good+chunks, "2000001\r\n"+strings.Repeat("x", 32<<20+1)), tooLarge, 413},
	} {
		refused, answer := refuse(t, strings.NewReader(test.request))

		if refused.Code != test.code || refused.Status != test.status ||
			answer.Code != test.status ||
			answer.Header().Get("Afakt-Llm-Gateway-Error") != test.code {
			t.Errorf("%s: %v, status %d", name, refused, answer.Code)
		}
	}
}

func TestRefusalHasAnthropicsShape(t *testing.T) {
	t.Parallel()

	_, answer := refuse(t, strings.NewReader("nonsense\r\n\r\n"))

	const want = `{"type":"error","error":{"type":"invalid_request_error",` +
		`"message":"afakt LLM gateway: invalid-request: the request can't be read"}}` + "\n"

	if answer.Body.String() != want || answer.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("headers %v, body %s", answer.Header(), answer.Body)
	}
}

func TestRefusalKeepsTheReadError(t *testing.T) {
	t.Parallel()

	for _, start := range []string{"POST", post(credential+beta+lengthOfTwo, "{")} {
		refused, _ := refuse(t, io.MultiReader(
			strings.NewReader(start), iotest.ErrReader(os.ErrDeadlineExceeded),
		))

		if !errors.Is(refused, os.ErrDeadlineExceeded) {
			t.Errorf("lost the deadline: %v", errors.Unwrap(refused))
		}
	}
}

func tokenOnlyInItsField(t *testing.T, got llm.ModelRequest, calls int) {
	t.Helper()

	var rest strings.Builder

	rest.WriteString(got.Method + got.Target + string(got.Body))

	swapped := 0

	for _, field := range got.Header {
		if strings.EqualFold(field.Name, "Authorization") && field.Value == "Bearer "+token {
			swapped++

			continue
		}

		rest.WriteString(field.Name + ":" + field.Value)
	}

	if swapped != calls || strings.Contains(rest.String(), token) {
		t.Fatalf("token fields %d, the rest %q", swapped, rest.String())
	}
}

// FuzzRebuild checks that no request puts the token anywhere but a placeholder's place.
func FuzzRebuild(f *testing.F) {
	body := "Content-Length: " + strconv.Itoa(len("{}")) + "\r\n"
	f.Add([]byte(post(credential+beta+body, "{}")))
	f.Add([]byte(post("Connection: authorization\r\n"+credential+beta, "")))
	f.Add([]byte(post(credential+credential+beta, "")))

	f.Fuzz(func(t *testing.T, data []byte) {
		if bytes.Contains(data, []byte(token)) {
			t.Skip("the request holds the token itself")
		}

		calls := 0
		counted := func() (llmgateway.Credential, error) {
			calls++

			return given()
		}

		got, err := llmgateway.Rebuild(bytes.NewReader(data), counted, unlimited)
		if err == nil {
			tokenOnlyInItsField(t, got, calls)

			return
		}

		refused, _ := refuse(t, bytes.NewReader(data))
		if refused.Status == 0 {
			t.Fatalf("a refusal without a status: %v", err)
		}
	})
}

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
