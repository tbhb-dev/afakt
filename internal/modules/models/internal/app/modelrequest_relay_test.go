// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/app/llmgateway:llmgateway_test --test_arg=-rapid.seed=SEED

// screen is the harness's side. It has only what was flushed.
type screen struct {
	*httptest.ResponseRecorder

	arrived int // The bytes of the body, or -1 before the head.
}

func (s *screen) Flush() { s.arrived = s.Body.Len() }

// pieces is an upstream body with one piece for each read. Before each read, it
// looks whether the harness has all that came before.
type pieces struct {
	left     [][]byte
	end      error
	together bool // The last piece comes with the end.

	harness *screen
	given   int
	late    bool
}

func (p *pieces) Read(into []byte) (int, error) {
	p.late = p.late || p.harness.arrived != p.given

	if len(p.left) == 0 {
		return 0, p.end
	}

	size := copy(into, p.left[0])
	p.given += size

	p.left[0] = p.left[0][size:]
	if len(p.left[0]) == 0 {
		p.left = p.left[1:]
	}

	if len(p.left) == 0 && p.together {
		return size, p.end
	}

	return size, nil
}

// drawPieces draws a body as a provider splits it. Some pieces are larger than one
// read of the gateway, and some quote the credential.
func drawPieces(run *rapid.T) [][]byte {
	return rapid.SliceOfN(rapid.OneOf(
		rapid.SliceOfN(rapid.Byte(), 0, 40),
		rapid.Just([]byte(token)),
		rapid.Map(rapid.IntRange(32<<10-1, 70<<10), func(size int) []byte {
			return bytes.Repeat([]byte("x"), size)
		}),
	), 0, 6).Draw(run, "pieces")
}

func drawHeader(run *rapid.T) http.Header {
	return rapid.MapOf(
		rapid.SampledFrom([]string{
			"Content-Encoding", "Content-Type", "Retry-After", "X-Quote",
			"Afakt-Llm-Gateway-Error", "Afakt-Other",
		}),
		rapid.SliceOfN(rapid.SampledFrom([]string{
			"gzip", "br", "zstd", "text/event-stream", "Bearer " + token, "",
		}), 1, 2),
	).Draw(run, "header")
}

// Whatever a provider sends, the harness gets the same status, headers and bytes,
// apart from the header that marks the gateway's own refusals. It gets each piece
// before the gateway asks for the next one. An answer that breaks off is
// cut for the harness too, after all that arrived.
func TestRelay(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		harnessSide := &screen{ResponseRecorder: httptest.NewRecorder(), arrived: -1}
		body := &pieces{ //nolint:exhaustruct_v5 // Nothing has been read yet.
			left:     drawPieces(run),
			end:      rapid.SampledFrom([]error{io.EOF, io.ErrUnexpectedEOF}).Draw(run, "end"),
			together: rapid.Bool().Draw(run, "together"),
			harness:  harnessSide,
		}
		status := rapid.SampledFrom([]int{200, 307, 401, 429, 529}).Draw(run, "status")
		header, sent := drawHeader(run), bytes.Join(body.left, nil)

		upstream := provider(
			func(context.Context, models.ModelRequest) (models.ModelResponse, io.ReadCloser, error) {
				return models.ModelResponse{
					Status: status,
					Header: maps.Clone(header),
				}, io.NopCloser(
					body,
				), nil
			},
		)
		forwarder := app.NewForwarder(upstream, slog.New(slog.DiscardHandler), ignoreTimeout)
		cut := false

		func() {
			//nolint:errorlint,err113 // Not wrapped.
			defer func() { cut = recover() == http.ErrAbortHandler }()

			message := strings.NewReader(harness())
			forwarder.Forward(t.Context(), harnessSide, message, token, binding())
		}()

		header["Date"] = nil // Go's server then doesn't add one.

		// No provider's answer may pass for one of the gateway's own refusals.
		delete(header, "Afakt-Llm-Gateway-Error")

		if harnessSide.Code != status || !reflect.DeepEqual(harnessSide.Header(), header) {
			run.Errorf("status %d, header %v", harnessSide.Code, harnessSide.Header())
		}

		if !bytes.Equal(harnessSide.Body.Bytes(), sent) || harnessSide.arrived != len(sent) {
			run.Errorf("%d bytes of %d arrived", harnessSide.arrived, len(sent))
		}

		if body.late {
			run.Error("a piece waited for the next one")
		}

		if cut == errors.Is(body.end, io.EOF) {
			run.Errorf("cut is %t after %v", cut, body.end)
		}
	})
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

	forwarder := app.NewForwarder(upstream, slog.New(slog.DiscardHandler), ignoreTimeout)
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
		"no length": {"HEAD", "", http.StatusNotFound, http.Header{"X-Two": {"2"}}},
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
			func(context.Context, models.ModelRequest) (models.ModelResponse, io.ReadCloser, error) {
				return models.ModelResponse{Status: test.status, Header: test.header.Clone()},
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
			func(context.Context, models.ModelRequest) (models.ModelResponse, io.ReadCloser, error) {
				return models.ModelResponse{Status: http.StatusOK, Header: header.Clone()},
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
