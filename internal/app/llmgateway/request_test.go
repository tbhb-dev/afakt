// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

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

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llm"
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
