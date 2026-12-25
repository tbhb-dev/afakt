// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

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

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/port"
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
// each piece before the gateway asks for the next one. An answer that breaks off is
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
		status := rapid.SampledFrom([]int{200, 400, 429, 529}).Draw(run, "status")
		header, sent := drawHeader(run), bytes.Join(body.left, nil)

		upstream := provider(func(context.Context, port.ModelRequest) (port.ModelResponse, error) {
			return port.ModelResponse{
				Status: status, Header: maps.Clone(header), Body: io.NopCloser(body),
			}, nil
		})
		forwarder := llmgateway.NewForwarder(upstream, slog.New(slog.DiscardHandler))
		cut := false

		func() {
			//nolint:errorlint,err113 // Not wrapped.
			defer func() { cut = recover() == http.ErrAbortHandler }()

			message := strings.NewReader(harness())
			forwarder.Forward(t.Context(), harnessSide, message, token, binding())
		}()

		// Only the gateway says what the gateway did.
		maps.DeleteFunc(header, func(name string, _ []string) bool {
			return strings.HasPrefix(name, "Afakt-")
		})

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
