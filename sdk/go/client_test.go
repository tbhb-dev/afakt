// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sdk_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// server answers with handler, and counts the requests that reach it.
func server(t *testing.T, handler http.HandlerFunc) (string, *atomic.Int32) {
	t.Helper()

	requests := new(atomic.Int32)
	answering := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requests.Add(1)
			handler(writer, request)
		}),
	)
	t.Cleanup(answering.Close)

	return answering.URL, requests
}

// at is the configuration for a server at an address.
func at(address string, timeout time.Duration, limit int64) sdk.Config {
	return sdk.Config{
		Address:   address,
		Socket:    "",
		CheckPeer: nil,
		Timeout:   timeout,
		MaxAnswer: limit,
	}
}

// on is the configuration for a server on a socket.
func on(socket string, check func(*net.UnixConn) error) sdk.Config {
	return sdk.Config{Address: "", Socket: socket, CheckPeer: check, Timeout: 0, MaxAnswer: 0}
}

func trust(*net.UnixConn) error { return nil }

var errRefused = errors.New("another user")

func refuse(*net.UnixConn) error { return errRefused }

// shortFolder is for a socket, whose path has a limit that the one of t.TempDir passes under Bazel.
func shortFolder() (string, error) {
	// On Windows, /tmp has no drive, and a socket's path has to be absolute.
	tmp, err := filepath.Abs("/tmp")
	if err != nil {
		return "", fmt.Errorf("make /tmp absolute: %w", err)
	}

	// Windows has no /tmp until something makes one.
	err = os.MkdirAll(tmp, 0o700)
	if err != nil {
		return "", fmt.Errorf("make /tmp: %w", err)
	}

	return os.MkdirTemp(tmp, "sdk")
}

// send does one request with a client of config, and returns the answer's body. A
// deadline above 0 is the caller's own.
func send(t *testing.T, config sdk.Config, method string, deadline time.Duration) (string, error) {
	t.Helper()

	ctx := t.Context()

	if deadline > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, deadline)
		defer cancel()
	}

	client, err := sdk.New(config)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request, err := http.NewRequestWithContext(ctx, method, client.URL(), http.NoBody)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	response, err := client.Do(request)
	if err != nil {
		return "", err
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)

	return string(body), err
}

// drop closes the connection without an answer.
func drop(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

// Only a read goes out a second time, and only once. After a lost answer to anything
// else, nobody knows what the server did.
func TestRepeatsOnlyARead(t *testing.T) {
	t.Parallel()

	for method, test := range map[string]struct {
		requests int32
		unknown  bool
	}{
		http.MethodGet: {2, false}, http.MethodHead: {2, false},
		http.MethodPost: {1, true}, http.MethodPatch: {1, true}, http.MethodDelete: {1, true},
		http.MethodPut: {1, true},
	} {
		address, requests := server(t, drop)

		_, err := send(t, at(address, 0, 0), method, 0)
		if err == nil || errors.Is(err, sdk.ErrUnknownResult) != test.unknown ||
			requests.Load() != test.requests {
			t.Errorf("%s: %d requests, %v", method, requests.Load(), err)
		}
	}
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		handler    http.HandlerFunc
		body, says string
	}{
		"a whole answer": {
			func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("12345678")) },
			"12345678", "",
		},
		"over the limit": {
			func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("123456789")) },
			"", "over the size limit",
		},
		"a problem, without control characters": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"X","detail":"a\u001bb"}`))
		}, "", "X: a b"},
		"no problem document": {
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) },
			"", "status 418 that this client can't read",
		},
		"a redirect, which it doesn't follow": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/else", http.StatusFound)
		}, "", "status 302"},
	} {
		address, requests := server(t, test.handler)
		limit := int64(8)

		if test.says != "" && test.says != "over the size limit" {
			limit = 0
		}

		body, err := send(t, at(address, 0, limit), http.MethodGet, 0)
		if body != test.body || (err == nil) != (test.says == "") ||
			err != nil && !strings.Contains(err.Error(), test.says) ||
			requests.Load() != 1 {
			t.Errorf("%s: %q, %v, %d requests", name, body, err, requests.Load())
		}
	}
}

// A request without a deadline gets the client's, and one with a deadline keeps it.
func TestTimeLimits(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	address, requests := server(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) }) // Before the server's Close, which waits for its handlers.

	_, err := send(t, at(address, 100*time.Millisecond, 0), http.MethodPost, 0)
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, sdk.ErrUnknownResult) {
		t.Errorf("the client's limit: %v", err)
	}

	_, err = send(t, at(address, time.Hour, 0), http.MethodGet, 100*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || requests.Load() != 2 {
		t.Errorf("the caller's limit: %v, %d requests", err, requests.Load())
	}
}

// Nothing goes to a process that the check refuses, and a request that never left
// has a result that's known.
func TestSocket(t *testing.T) {
	t.Parallel()

	// A socket's path has a short limit, which a test's own folder can pass.
	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(folder, "s")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	requests := new(atomic.Int32)
	answering := httptest.NewUnstartedServer(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			requests.Add(1)
		}),
	)
	answering.Listener = listener
	answering.Start()
	t.Cleanup(func() {
		answering.Close()

		_ = os.RemoveAll(folder)
	})

	for name, test := range map[string]struct {
		config sdk.Config
		want   error
	}{
		"trusted":    {on(socket, trust), nil},
		"refused":    {on(socket, refuse), errRefused},
		"no socket":  {on(socket+"x", trust), sdk.ErrUnreachable},
		"no address": {at("http://127.0.0.1:1", 0, 0), sdk.ErrUnreachable},
	} {
		_, err = send(t, test.config, http.MethodPost, 0)
		if !errors.Is(err, test.want) || errors.Is(err, sdk.ErrUnknownResult) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if requests.Load() != 1 {
		t.Errorf("%d requests reached the server", requests.Load())
	}
}

// A socket needs a check of who answers.
func TestConfig(t *testing.T) {
	t.Parallel()

	both := on("/s", trust)
	both.Address = "http://a"

	for name, config := range map[string]sdk.Config{
		"nothing": at("", 0, 0), "a socket without a check": on("/s", nil), "a relative socket": on("s", trust),
		"both": both,
	} {
		_, err := sdk.New(config)
		if !errors.Is(err, sdk.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestJSONLinesWaitForBytes(t *testing.T) {
	t.Parallel()

	const timeout = 500 * time.Millisecond

	next := make(chan struct{})
	address, _ := server(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/jsonl; charset=utf-8")
		_, _ = io.WriteString(writer, "1\n")
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-next:
		case <-request.Context().Done():
			return
		}

		_, _ = io.WriteString(writer, "2\n")
		_ = http.NewResponseController(writer).Flush()

		<-request.Context().Done()
	})

	client, err := sdk.New(at(address, timeout, 2))
	if err != nil {
		panic(err)
	}

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		panic(err)
	}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = response.Body.Close() }()

	expectLine(t, response.Body, "1\n")

	// The caller can spend more than Timeout processing a line. MaxAnswer
	// limits a read, so a second line can take the stream past the same limit.
	<-time.After(2 * timeout)
	close(next)

	expectLine(t, response.Body, "2\n")

	var line [2]byte

	_, err = response.Body.Read(line[:])
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("waiting for a third line: %v", err)
	}
}

func expectLine(t *testing.T, reader io.Reader, want string) {
	t.Helper()

	line := make([]byte, len(want))

	_, err := io.ReadFull(reader, line)
	if err != nil || string(line) != want {
		t.Fatalf("read %q, want %q: %v", line, want, err)
	}
}
