// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// serverLimit stands for the server's time limit, and slowBody is how long a body
	// takes that misses it.
	serverLimit = 500 * time.Millisecond
	slowBody    = 3 * serverLimit
)

// sendSlowly sends body in two halves with pause between them, as a slow link does. It
// says whether the answer came before it began to write the second half, and returns an
// error if the server cut the request instead of answering it.
func sendSlowly(
	t *testing.T, using *http.Client, method, address string, body []byte, pause time.Duration,
) (int, bool, error) {
	t.Helper()

	reader, writer := io.Pipe()
	answered := make(chan struct{})

	var rest atomic.Bool

	go func() {
		half := len(body) / 2
		_, err := writer.Write(body[:half])

		select {
		case <-answered:
		case <-time.After(pause):
			rest.Store(true)

			if err == nil {
				_, err = writer.Write(body[half:])
			}
		}

		_ = writer.CloseWithError(err)
	}()

	defer close(answered)

	request, err := http.NewRequestWithContext(t.Context(), method, address, reader)
	if err != nil || request == nil {
		return 0, false, fmt.Errorf("make the request: %w", err)
	}

	request.ContentLength = int64(len(body))
	request.Header.Set("Content-Type", "application/octet-stream")

	response, err := using.Do(request)
	if err != nil {
		return 0, false, fmt.Errorf("send the request: %w", err)
	}

	early := !rest.Load()

	defer func() { _ = response.Body.Close() }()

	_, err = io.Copy(io.Discard, response.Body)
	if err != nil {
		return 0, false, fmt.Errorf("read the answer: %w", err)
	}

	return response.StatusCode, early, nil
}

// patchServer is a worker API with a short time limit, and a client of a worker of it.
func patchServer(t *testing.T, fake *patchWorkloads) (*listener, *http.Client) {
	t.Helper()

	world := newStand(t)
	world.patches, world.limit = fake, serverLimit
	server := world.serve(world.deps())
	world.known(oldWorker)

	return server, client(t, server, world.identity("/worker/"+oldWorker))
}

func patchAddress(server *listener) string {
	return server.URL + "/v1/workload-instances/" + heldInstance +
		"/patch?run=2&reservation=3&digest=sha256:" +
		"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
}

// A patch that arrives slower than the server's limit is taken whole, and its answer
// still arrives.
func TestSlowPatchIsTaken(t *testing.T) {
	t.Parallel()

	fake := new(patchWorkloads)
	server, using := patchServer(t, fake)
	patch := bytes.Repeat([]byte("a line of a patch\n"), 3<<20/18)

	status, _, err := sendSlowly(t, using, http.MethodPut, patchAddress(server), patch, slowBody)
	if status != http.StatusOK || err != nil {
		t.Fatalf("got %d %v", status, err)
	}

	if !bytes.Equal(fake.body, patch) {
		t.Errorf("got %d bytes of %d", len(fake.body), len(patch))
	}
}

// A patch gets no longer to arrive than the caller's certificate lasts.
func TestSlowPatchEndsWithCertificate(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	world.patches, world.limit = new(patchWorkloads), serverLimit
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))

	// The certificate is for an hour, so this leaves it a few of the server's limits.
	world.advance(time.Hour - 4*serverLimit)

	_, early, err := sendSlowly(
		t, using, http.MethodPut, patchAddress(server), make([]byte, 1<<10), time.Minute,
	)
	if err != nil || !early {
		t.Errorf("the read outlasted the certificate: early=%t, %v", early, err)
	}
}

// Every other route keeps the server's limit.
func TestSlowBodyOfAnotherRouteIsCut(t *testing.T) {
	t.Parallel()

	server, using := patchServer(t, new(patchWorkloads))
	address := server.URL + "/v1/workload-instances/" + heldInstance +
		"/output?run=2&reservation=3&stream=stdout&offset=0&digest=sha256:" +
		"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

	// The server answers 400, or resets the stream at its limit for the answer.
	status, _, err := sendSlowly(t, using, http.MethodPost, address, make([]byte, 1<<10), slowBody)
	if err == nil && status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
}

// A worker that may not send the patch has its answer before the body is there.
func TestRefusedPatchIsNotWaitedFor(t *testing.T) {
	t.Parallel()

	fake := new(patchWorkloads)
	fake.refused = workloads.ErrWorkloadNotFound
	server, using := patchServer(t, fake)

	status, early, err := sendSlowly(
		t, using, http.MethodPut, patchAddress(server), make([]byte, 1<<20), time.Minute,
	)
	if status != http.StatusNotFound || err != nil || fake.calls != 0 {
		t.Errorf("got %d %v with %d calls to store", status, err, fake.calls)
	}

	if !early {
		t.Error("the answer waited for the second half of the body")
	}
}
