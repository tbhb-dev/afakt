// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
)

const (
	token        = "sk-ant-oat01-made-up-for-this-test-only" //nolint:gosec // Made up.
	encodedToken = "sk%2Dmade%2Dup"                          //nolint:gosec // Made up.
	eventStream  = "text/event-stream; charset=utf-8"
	jsonBody     = "application/json"
	unscannable  = "response-unscannable: "
	echoed       = "credential-echo"
	gzipped      = "gzip"
)

// chunks is an upstream body that returns one chunk for each read.
type chunks struct {
	left []string
	end  error
}

func (c *chunks) Read(p []byte) (int, error) {
	if len(c.left) == 0 {
		return 0, c.end
	}

	size := copy(p, c.left[0])

	c.left[0] = c.left[0][size:]
	if c.left[0] == "" {
		c.left = c.left[1:]
	}

	return size, nil
}

func response(status int, header http.Header, body io.Reader) *http.Response {
	//nolint:exhaustruct_v5 // Relay reads these alone.
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(body)}
}

type answer struct {
	*httptest.ResponseRecorder

	log bytes.Buffer
	cut bool
}

// relay runs the check and records what the harness would get. It also searches
// everything that left the check for the token.
func relay(t *testing.T, status int, header http.Header, body io.Reader) *answer {
	t.Helper()

	//nolint:exhaustruct_v5 // The log starts empty, and nothing is cut yet.
	got := &answer{ResponseRecorder: httptest.NewRecorder()}
	log := slog.New(slog.NewTextHandler(&got.log, nil))
	check := llmgateway.NewEchoCheck(log, token, encodedToken)

	func() {
		defer func() {
			if reason := recover(); reason != nil {
				if reason != http.ErrAbortHandler { //nolint:errorlint,err113 // Not wrapped.
					panic(reason)
				}

				got.cut = true
			}
		}()

		//nolint:bodyclose // NopCloser.
		check.Relay(t.Context(), got, response(status, header, body))
	}()

	var headers bytes.Buffer

	err := got.Header().Write(&headers)
	if err != nil {
		t.Fatal(err)
	}

	for _, secret := range []string{token, encodedToken} {
		for _, output := range []string{headers.String(), got.Body.String(), got.log.String()} {
			if strings.Contains(output, secret) {
				t.Fatalf("the token left the check: %q", output)
			}
		}
	}

	return got
}

func compress(t *testing.T, body string) string {
	t.Helper()

	var out bytes.Buffer

	w := gzip.NewWriter(&out)
	_, err := io.WriteString(w, body)

	err = errors.Join(err, w.Close())
	if err != nil {
		t.Fatal(err)
	}

	return out.String()
}

func TestRelayCutsTokenSplitAtEveryOffset(t *testing.T) {
	t.Parallel()

	for _, secret := range []string{token, encodedToken} {
		for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
			for offset := range len(secret) + 1 {
				got := relay(t, status, http.Header{}, &chunks{
					left: []string{"before " + secret[:offset], secret[offset:] + " after"},
					end:  io.EOF,
				})

				// The first read is dropped too if it holds the whole token.
				if !got.cut || got.Body.Len() > 0 && got.Body.String() != "before " ||
					!strings.Contains(got.log.String(), "reason=credential-echo") {
					t.Fatalf("status %d, offset %d: body %q, log %q",
						status, offset, got.Body, got.log.String())
				}
			}
		}
	}
}

func TestRelayRefusesTokenInHeader(t *testing.T) {
	t.Parallel()

	got := relay(t, http.StatusOK,
		http.Header{"X-Echo": {"clean", "Bearer " + token}}, strings.NewReader("body"))

	if got.Code != http.StatusBadGateway || got.Header().Get("Afakt-Gateway-Error") != echoed {
		t.Fatalf("status %d, body %q", got.Code, got.Body)
	}
}

func TestRelayPassesCleanAnswerUnchanged(t *testing.T) {
	t.Parallel()

	// Starts of the token, one of them at the very end.
	body := []string{"one " + token[:9], " two " + token[:len(token)-1]}
	got := relay(t, http.StatusTooManyRequests, http.Header{"Retry-After": {"3"}},
		&chunks{left: []string{body[0], body[1]}, end: io.EOF})

	if got.cut || got.Code != http.StatusTooManyRequests || got.Header().Get("Retry-After") != "3" {
		t.Fatalf("cut %t, status %d, headers %v", got.cut, got.Code, got.Header())
	}

	if got.Body.String() != body[0]+body[1] {
		t.Fatalf("body %q", got.Body)
	}
}

func TestRelayCutsAnswerThatUpstreamBreaksOff(t *testing.T) {
	t.Parallel()

	got := relay(t, http.StatusOK, http.Header{}, &chunks{
		left: []string{"data: " + token[:9]},
		end:  io.ErrUnexpectedEOF,
	})

	if !got.cut || got.Body.String() != "data: " {
		t.Fatalf("cut %t, body %q", got.cut, got.Body)
	}
}

func TestRelayChecksGzip(t *testing.T) {
	t.Parallel()

	header := http.Header{"Content-Encoding": {gzipped}}

	clean := compress(t, "nothing to see")
	got := relay(t, http.StatusBadRequest, header, strings.NewReader(clean))

	if got.Code != http.StatusBadRequest || got.Body.String() != clean {
		t.Fatalf("status %d, headers %v, body %q", got.Code, got.Header(), got.Body)
	}

	// The padding moves the token across every boundary of the decoder's reads.
	for offset := range len(token) + 1 {
		body := compress(t, strings.Repeat(".", 32<<10-offset)+token)
		got = relay(t, http.StatusUnauthorized, header, strings.NewReader(body))

		if got.Code != http.StatusBadGateway || got.Header().Get("Afakt-Gateway-Error") != echoed {
			t.Fatalf("offset %d: status %d, body %q", offset, got.Code, got.Body)
		}
	}
}

func TestRelayRefusesWhatItCantCheck(t *testing.T) {
	t.Parallel()

	clean := compress(t, "clean")

	for name, test := range map[string]struct {
		encoding, kind, body, want string
	}{
		"stream": {gzipped, eventStream, clean, "compressed-stream: "},
		"coding": {"br", jsonBody, "x", unscannable},
		"size":   {gzipped, jsonBody, strings.Repeat("x", 8<<20+1), unscannable},
		"broken": {gzipped, jsonBody, "not gzip", unscannable},
		"short":  {gzipped, jsonBody, clean[:len(clean)-4], unscannable},
	} {
		header := http.Header{"Content-Encoding": {test.encoding}, "Content-Type": {test.kind}}
		got := relay(t, http.StatusOK, header, strings.NewReader(test.body))

		if got.Code != http.StatusBadGateway || !strings.Contains(got.Body.String(), test.want) {
			t.Fatalf("%s: status %d, body %q", name, got.Code, got.Body)
		}

		if !strings.Contains(got.Body.String(), "CLAUDE_CODE_DISABLE_RESPONSE_COMPRESSION") {
			t.Fatalf("%s: no way out in %q", name, got.Body)
		}
	}
}

// TestRelayDoesNotDelayStream reads each event before the provider sends the
// next one, over a real connection.
func TestRelayDoesNotDelayStream(t *testing.T) {
	t.Parallel()

	upstream, provider := io.Pipe()
	check := llmgateway.NewEchoCheck(slog.New(slog.DiscardHandler), token)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		//nolint:bodyclose // A pipe.
		check.Relay(r.Context(), w,
			response(http.StatusOK, http.Header{"Content-Type": {eventStream}}, upstream))
	}))
	t.Cleanup(server.Close)
	// Runs before the server closes, so that a failed test doesn't wait for it.
	t.Cleanup(func() { _ = provider.Close() })

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if resp == nil {
		t.Fatal("no answer")

		return
	}

	t.Cleanup(func() { _ = resp.Body.Close() })

	readEachEvent(t, provider, bufio.NewReader(resp.Body))
}

func readEachEvent(t *testing.T, provider io.Writer, events *bufio.Reader) {
	t.Helper()

	for _, event := range []string{"data: one\n", "data: two\n"} {
		_, err := io.WriteString(provider, event)
		if err != nil {
			t.Fatal(err)
		}

		got, err := events.ReadString('\n')
		if err != nil || got != event {
			t.Fatalf("event %q, error %v", got, err)
		}
	}

	// A token ends the connection, so the answer can't pass for a whole one.
	_, err := io.WriteString(provider, token)
	if err != nil {
		t.Fatal(err)
	}

	rest, err := io.ReadAll(events)
	if err == nil || len(rest) != 0 {
		t.Fatalf("rest %q, error %v", rest, err)
	}
}
