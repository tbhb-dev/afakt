// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// inputsFake answers with one input or an error.
type inputsFake struct {
	input workload.Input
	err   error
}

func (f inputsFake) ReadInput(context.Context, workload.InputRequest) (workload.Input, error) {
	return f.input, f.err
}

func holding(data []byte, digest string) inputsFake {
	return inputsFake{input: workload.Input{Data: data, Digest: digest}, err: nil}
}

func failing(err error) inputsFake {
	var none workload.Input

	return inputsFake{input: none, err: err}
}

// serveInput starts a server with the input route, and returns the route and the
// address of the start's input.
func serveInput(t *testing.T, inputs Inputs, limit time.Duration) (*inputTransfers, string) {
	t.Helper()

	route := &inputTransfers{
		log: quiet(), inputs: inputs, limit: limit,
		slots: make(chan struct{}, workload.MaxInputTransfers),
	}
	mux := http.NewServeMux()
	mux.Handle("GET /v1/starts/{id}/input", route)

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return route, server.URL + "/v1/starts/" + partStart + "/input?" + claimQuery
}

// answered is the answer to a fetch. The test's end closes its body.
type answered struct {
	status int
	header http.Header
	body   io.ReadCloser
}

func fetch(t *testing.T, address string) answered {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil || response == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(func() { _ = response.Body.Close() })

	return answered{response.StatusCode, response.Header, response.Body}
}

// free waits until no transfer holds a slot.
func free(t *testing.T, route *inputTransfers) {
	t.Helper()

	for deadline := time.Now().Add(20 * time.Second); len(route.slots) > 0; {
		if time.Now().After(deadline) {
			t.Fatalf("%d transfers stay open", len(route.slots))
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// An input of 8 MiB reaches a slow worker whole, and an empty one is an answer
// with a size and a digest too.
func TestInputRouteSendsWholeInputs(t *testing.T) {
	t.Parallel()

	for _, data := range []string{strings.Repeat("a", workload.MaxInputSize), ""} {
		digest := workload.Digest([]byte(data))
		route, address := serveInput(t, holding([]byte(data), digest), time.Minute)

		response := fetch(t, address)
		if response.status != http.StatusOK ||
			response.header.Get("Content-Length") != strconv.Itoa(len(data)) ||
			response.header.Get("Afakt-Content-Digest") != digest {
			t.Errorf("got %d %v", response.status, response.header)
		}

		var got []byte

		part := make([]byte, 1<<20)

		for {
			time.Sleep(10 * time.Millisecond) // A worker that reads slowly.

			count, err := response.body.Read(part)
			got = append(got, part[:count]...)

			if err != nil {
				break
			}
		}

		if string(got) != data {
			t.Errorf("got %d bytes of %d", len(got), len(data))
		}

		free(t, route)
	}
}

// A worker that goes away or stops reading leaves nothing open, and neither does
// the limit. While the slots are full, another transfer is refused.
func TestInputRouteEndsTransfers(t *testing.T) {
	t.Parallel()

	large := holding(make([]byte, workload.MaxInputSize), "")

	route, address := serveInput(t, large, time.Minute)
	stalled := make([]answered, 0, workload.MaxInputTransfers)

	for range workload.MaxInputTransfers {
		stalled = append(stalled, fetch(t, address))
	}

	if response := fetch(t, address); response.status != http.StatusServiceUnavailable {
		t.Errorf("one transfer too many got %d", response.status)
	}

	for _, response := range stalled {
		_ = response.body.Close()
	}

	free(t, route)

	// The limit ends a transfer to a worker that doesn't read.
	route, address = serveInput(t, large, 200*time.Millisecond)
	response := fetch(t, address)

	free(t, route)

	got, err := io.ReadAll(response.body)
	if err == nil || len(got) == workload.MaxInputSize {
		t.Errorf("a transfer past its limit: %d bytes, %v", len(got), err)
	}
}

// Each problem is an answer of its own, without a byte of the input.
func TestInputRouteRefuses(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		inputs Inputs
		status int
		code   string
	}{
		{nil, http.StatusServiceUnavailable, codeNoWorkers},
		{failing(workload.ErrNoInput), http.StatusNoContent, ""},
		{failing(workload.ErrNotFound), http.StatusNotFound, codeNotFound},
		{failing(workload.ErrInputRefused), http.StatusConflict, "input-not-accepted"},
		{failing(workload.ErrContentDamaged), http.StatusInternalServerError, "input-damaged"},
		{
			failing(workload.ErrContentStoreUnavailable),
			http.StatusServiceUnavailable,
			"content-store-unavailable",
		},
		{failing(io.ErrUnexpectedEOF), http.StatusServiceUnavailable, codeNoDatabase},
	} {
		route, address := serveInput(t, row.inputs, time.Minute)
		response := fetch(t, address)

		body, err := io.ReadAll(response.body)
		if err != nil || response.status != row.status ||
			!strings.Contains(string(body), row.code) ||
			row.code == "" && len(body) != 0 {
			t.Errorf("%s: got %d %s, %v", row.code, response.status, body, err)
		}

		free(t, route)

		invalid := fetch(t, strings.Replace(address, "run=3", "run=0", 1))
		if row.inputs != nil && invalid.status != http.StatusBadRequest {
			t.Errorf("an invalid query got %d", invalid.status)
		}
	}
}
