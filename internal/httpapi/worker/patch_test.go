// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
)

// patchDigest is any digest: the stand-in for the module checks none.
const patchDigest = "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

// slowBody is a body on a slow link: its second half arrives after the server's
// limit for a request has passed.
type slowBody struct {
	first, rest io.Reader
	waited      bool
}

func newSlowBody(data []byte) *slowBody {
	return &slowBody{
		first: bytes.NewReader(data[:len(data)/2]), rest: bytes.NewReader(data[len(data)/2:]),
		waited: false,
	}
}

func (b *slowBody) Read(into []byte) (int, error) {
	count, err := b.first.Read(into)
	if count > 0 || err != io.EOF {
		return count, err
	}

	if !b.waited {
		time.Sleep(httpserver.Timeout + time.Second)

		b.waited = true
	}

	return b.rest.Read(into)
}

// sendSlowly sends data as a slow link does.
func sendSlowly(
	t *testing.T, using *http.Client, method, address string, data []byte,
) (*http.Response, error) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, address, newSlowBody(data))
	if err != nil || request == nil {
		t.Fatal(err)

		return nil, err
	}

	request.ContentLength = int64(len(data))
	request.Header.Set("Content-Type", "application/octet-stream")

	return using.Do(request)
}

// A worker that may not send the patch has its answer without sending it.
func TestRefusedPatchIsNotRead(t *testing.T) {
	t.Parallel()

	fake, world := new(patchWorkloads), newStand(t)
	fake.refused = workloads.ErrPatchRefused
	world.patches = fake
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))

	body, never := io.Pipe()

	t.Cleanup(func() { _ = never.Close() })

	// Less than the server's limit, so that no limit has ended the request.
	ctx, cancel := context.WithTimeout(t.Context(), httpserver.Timeout-time.Second)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodPut,
		server.URL+"/v1/workload-instances/"+heldInstance+
			"/patch?run=2&reservation=3&digest="+patchDigest, body)
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	request.ContentLength = 1 << 20

	response, err := using.Do(request)
	if err != nil || response == nil {
		t.Fatal("no answer before the body:", err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusConflict || fake.calls != 0 {
		t.Errorf("got %d (calls=%d)", response.StatusCode, fake.calls)
	}
}

// A patch gets longer than the server gives a request, and no other route does.
func TestSlowPatchUpload(t *testing.T) {
	t.Parallel()

	fake, world := new(patchWorkloads), newStand(t)
	world.patches = fake
	server := world.serve(world.deps())
	world.known(oldWorker)
	identity := world.identity("/worker/" + oldWorker)
	instance := server.URL + "/v1/workload-instances/" + heldInstance
	payload := bytes.Repeat([]byte("+a line of a patch\n"), 1<<17)
	query := "?run=2&reservation=3&digest=" + patchDigest

	t.Run("patch", func(t *testing.T) {
		t.Parallel()

		response, err := sendSlowly(t, client(t, server, identity), http.MethodPut,
			instance+"/patch"+query, payload)
		if err != nil {
			t.Fatalf("the slow patch was cut: %v", err)
		}

		defer func() { _ = response.Body.Close() }()

		answered, err := io.ReadAll(response.Body)
		must(t, err)

		if response.StatusCode != http.StatusOK || !bytes.Equal(fake.body, payload) {
			t.Errorf("got %d %s, and %d of %d bytes", response.StatusCode, answered,
				len(fake.body), len(payload))
		}
	})

	t.Run("output", func(t *testing.T) {
		t.Parallel()

		// A part within the route's size limit, so that only its time is over.
		response, err := sendSlowly(t, client(t, server, identity), http.MethodPost,
			instance+"/output"+query+"&stream=Stdout&offset=0", payload[:64<<10])
		if err != nil {
			return // The server reset the stream.
		}

		defer func() { _ = response.Body.Close() }()

		// A handler that ran would panic here, and answer 500.
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("the slow output part got %d, and not cut", response.StatusCode)
		}
	})
}
