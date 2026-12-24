// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

const (
	busy    = "503|llm-gateway-busy|1|"
	largest = 32 << 20
	chunked = credential + beta + "Transfer-Encoding: chunked\r\n"
	whole   = "<nil>"     // No refusal.
	last    = "0\r\n\r\n" // The chunk that ends a body.
)

var errNoRoom = errors.New("no room")

// verdict is an answer's status and code, and what it says about another try.
func verdict(status int, header http.Header) string {
	return fmt.Sprintf("%d|%s|%s|%s", status, header.Get("Afakt-Llm-Gateway-Error"),
		header.Get("Retry-After"), header.Get("X-Should-Retry"))
}

func wantHeld(t *testing.T, forwarder *llmgateway.Forwarder, want int64) {
	t.Helper()

	if got, workloads := forwarder.Held(); got != want || (got == 0) != (workloads == 0) {
		t.Fatalf("%d bytes held for %d workloads, want %d", got, workloads, want)
	}
}

func bindingOf(workload string) llmgateway.Binding {
	bound := binding()
	bound.Scope.WorkloadID = workload

	return bound
}

// upload is a request that has sent only a part.
type upload struct {
	*caller

	cancel context.CancelFunc
	cut    chan bool
}

func startUpload(t *testing.T, forwarder *llmgateway.Forwarder, workload, part string) upload {
	t.Helper()

	request, send := io.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	started := upload{&caller{ //nolint:exhaustruct_v5 // No timer has started.
		ResponseRecorder: httptest.NewRecorder(), request: request, expired: make(chan struct{}),
	}, cancel, make(chan bool, 1)}

	go func() { _, _ = io.WriteString(send, part) }()
	go func() {
		defer func() { started.cut <- recover() != nil }()

		forwarder.Forward(ctx, started, request, token, bindingOf(workload))
	}()

	synctest.Wait()

	return started
}

// A body counts from its head on, before a byte of it arrives, and until its
// request ends.
func TestForwardLimitsMemory(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		forwarder := llmgateway.NewForwarder(provider(full), slog.New(slog.DiscardHandler))
		claim := post(credential+beta+"Content-Length: 33554432\r\n", "")
		open := make([]upload, 0, 18)

		open = append(open, startUpload(t, forwarder, "chunks", post(chunked, "2\r\n{")))
		wantHeld(t, forwarder, 32<<10)
		open[0].cancel()
		synctest.Wait()

		for count, workload := range []string{"a", "b", "c", "d"} {
			// The workloads before this one are at their limit.
			wantVerdict(t, forwarder, "e", harness(), "200|||")
			wantVerdict(t, forwarder, "e", post(chunked, "2\r\n{}\r\n"+last), "200|||")
			wantVerdict(t, forwarder, "e", post(chunked, "2\r\n{}x"), "400|invalid-request||")

			for range 4 {
				open = append(open, startUpload(t, forwarder, workload, claim))
			}

			wantVerdict(t, forwarder, workload, harness(), busy)
			wantVerdict(t, forwarder, workload, post(chunked, "2\r\n{}\r\n"+last), busy)
			wantHeld(t, forwarder, int64(count+1)*4*largest)
		}

		wantVerdict(t, forwarder, "e", harness(), busy)

		// This one is refused, but its context ends while the rest is read.
		open = append(open, startUpload(t, forwarder, "e", claim))

		for _, one := range open {
			one.cancel()

			if !<-one.cut || len(one.Header()) != 0 {
				t.Errorf("a canceled request got the header %v", one.Header())
			}
		}

		wantHeld(t, forwarder, 0)
	})
}

// wantVerdict sends a whole request.
func wantVerdict(t *testing.T, forwarder *llmgateway.Forwarder, workload, message, want string) {
	t.Helper()

	answer := httptest.NewRecorder()
	forwarder.Forward(t.Context(), answer, strings.NewReader(message), token, bindingOf(workload))

	if got := verdict(answer.Code, answer.Header()); got != want {
		t.Errorf("workload %s: got %s, want %s", workload, got, want)
	}
}

func TestRebuildCountsChunks(t *testing.T) {
	t.Parallel()

	chunk := func(size int) string {
		return strconv.FormatInt(int64(size), 16) + "\r\n" + strings.Repeat("x", size) + "\r\n"
	}

	// The buffers have 32 KiB, 64 KiB, and so on, and at last 32 MiB and a byte.
	for name, test := range map[string]struct {
		body, code string
		room       int64 // For the old and the new buffer.
		size       int
	}{
		"small":      {chunk(5) + last, whole, 32 << 10, 5},
		"short last": {chunk(32<<10) + chunk(3) + last, whole, 96 << 10, 32<<10 + 3},
		"no room":    {chunk(32<<10) + last, errNoRoom.Error(), 96<<10 - 1, 0},
		"broken":     {chunk(32<<10) + "3\r\nxxxx\r\n" + last, "invalid-request", 96 << 10, 0},
		"largest":    {chunk(largest) + last, whole, 48<<20 + 1, largest},
		"over":       {chunk(largest+1) + last, "request-too-large", 48<<20 + 1, 0},
	} {
		room := test.room
		got, err := llmgateway.Rebuild(
			strings.NewReader(post(chunked, test.body)), token, func(size int64) error {
				if size > room {
					return errNoRoom
				}

				room -= size

				return nil
			},
		)

		code, _, _ := strings.Cut(fmt.Sprint(err), ":")
		if code != test.code || len(got.Body) != test.size {
			t.Errorf("%s: %d bytes, error %v", name, len(got.Body), err)
		}
	}
}

// uploadAll sends a whole request on a connection of its own before it reads. It
// returns the answer's verdict, header and body once the handler is done.
func uploadAll(
	t *testing.T, handler http.HandlerFunc, message string,
) (string, http.Header, string) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	_, err = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: gateway\r\nContent-Length: "+
		strconv.Itoa(len(message))+"\r\n\r\n"+message)
	if err != nil {
		t.Fatalf("the upload broke off: %v", err)
	}

	got, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil || got == nil {
		t.Fatal(err)

		return "", nil, ""
	}

	defer func() { _ = got.Body.Close() }()

	body, err := io.ReadAll(got.Body)
	if err != nil {
		t.Fatal(err)
	}

	server.Close() // Waits for the handler, and so for its log line.

	return verdict(got.StatusCode, got.Header), got.Header, string(body)
}

func TestRefusalWaitsForUpload(t *testing.T) {
	t.Parallel()

	body := strings.Repeat("x", 5<<20)
	fields := credential + beta + "Content-Length: " + strconv.Itoa(len(body)) + "\r\n"
	other := binding()
	other.Profile.Provider = llmprofile.OpenAIAPI

	for want, bound := range map[string]llmgateway.Binding{
		"404|route-not-allowed||":         binding(),
		"403|provider-unsupported||false": other,
	} {
		// Without a provider, sending would panic.
		forwarder := llmgateway.NewForwarder(nil, slog.New(slog.DiscardHandler))

		got, _, _ := uploadAll(t, func(w http.ResponseWriter, r *http.Request) {
			forwarder.Forward(r.Context(), w, r.Body, token, bound)
		}, inner("POST", "/other", fields, body))
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
