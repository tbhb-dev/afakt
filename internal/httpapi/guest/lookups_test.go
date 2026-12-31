// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest_test

import (
	"encoding/binary"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
)

// lookupStream opens the one stream of name lookups of a guest that fake stands for, over HTTP/2. It returns where
// the host writes its answers, and where it reads the queries.
func lookupStream(t *testing.T, fake *fakeGuest) (*io.PipeWriter, io.Reader) {
	t.Helper()

	handler, err := guest.New(guest.Deps{Guest: fake})
	if err != nil || handler == nil {
		t.Fatal(err)

		return nil, nil
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)

	client, err := guestclient.NewClient(server.URL, guestclient.WithHTTPClient(server.Client()))
	if err != nil || client == nil {
		t.Fatal(err)

		return nil, nil
	}

	body, answers := io.Pipe()

	t.Cleanup(func() { _ = answers.Close() })

	response, err := client.LookupsWithBody(t.Context(), "application/octet-stream", body)
	if err != nil || response == nil {
		t.Fatal(err)

		return nil, nil
	}

	t.Cleanup(func() { _ = response.Body.Close() })

	if response.StatusCode != http.StatusOK || response.ProtoMajor != 2 {
		t.Fatalf("got %s over %s", response.Status, response.Proto)
	}

	return answers, response.Body
}

// framed is a message as DNS over TCP sends it, after two bytes of its length.
func framed(t *testing.T, message string) string {
	t.Helper()

	size := len(message)
	if size < 0 || size > math.MaxUint16 {
		t.Fatalf("a message of %d bytes has no frame", size)

		return ""
	}

	return string(binary.BigEndian.AppendUint16(nil, uint16(size))) + message
}

// The queries of the guest's programs go to the host, and the host's answers come back, each as one whole message.
// The end of the host's answers ends the stream.
func TestLookupsCarryWholeMessages(t *testing.T) {
	t.Parallel()

	fake := newFake()
	answers, queries := lookupStream(t, fake)

	for _, query := range []string{"a query", "", strings.Repeat("q", math.MaxUint16)} {
		fake.lookups <- []byte(query)

		take(t, queries, framed(t, query))

		// In two parts, because a message can arrive in parts.
		answer := framed(t, query)
		for _, part := range []string{answer[:1], answer[1:]} {
			_, err := io.WriteString(answers, part)
			if err != nil {
				t.Fatal(err)
			}
		}

		if got := <-fake.answers; string(got) != query {
			t.Fatalf("got an answer of %d bytes, want %d", len(got), len(query))
		}
	}

	err := answers.Close()
	if err != nil {
		t.Fatal(err)
	}

	ends(t, queries)
}

// A query that no frame can hold ends the stream, and none of it goes out.
func TestLookupsRefuseAQueryOverAFrame(t *testing.T) {
	t.Parallel()

	fake := newFake()
	_, queries := lookupStream(t, fake)

	fake.lookups <- make([]byte, math.MaxUint16+1)

	ends(t, queries)
}
