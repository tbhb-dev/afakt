// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhooks_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	key  = "a-key-of-the-load-checks-with-32-bytes-or-more"
	hook = "POST /webhooks/github HTTP/1.1\r\nHost: a\r\n"
)

// payload is a pull_request webhook of size bytes.
func payload(size int) []byte {
	const (
		head = `{"number":42,"repository":{"id":1296269},"pull_request":{"head":` +
			`{"sha":"6dcb09b5b57875f334f61aebed695e2e4193db5e"},"title":"`
		tail = `"}}`
	)

	return []byte(head + string(bytes.Repeat([]byte("a"), size-len(head)-len(tail))) + tail)
}

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write(body)

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// client is an HTTP client with up to connections to each address.
func client(connections int) *http.Client {
	transport := new(http.Transport)
	transport.MaxConnsPerHost, transport.MaxIdleConnsPerHost = connections, connections

	found := new(http.Client)
	found.Transport, found.Timeout = transport, 30*time.Second

	return found
}

// request is a webhook to send. Without declared, it has no Content-Length.
type request struct {
	body                []byte
	signature, delivery string
	declared            bool
}

// send posts a webhook to the webhook's route, and returns the status, or 0 without one.
func send(ctx context.Context, sender *http.Client, address string, hook request) int {
	// A request goes on when ctx ends, so that each one gets its answer.
	req, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost,
		"http://"+address+"/webhooks/github", bytes.NewReader(hook.body))
	if err != nil {
		return 0
	}

	if !hook.declared {
		req.ContentLength, req.GetBody = -1, nil
	}

	req.Header.Set("X-Github-Event", "pull_request")
	req.Header.Set("X-Github-Delivery", hook.delivery)
	req.Header.Set("X-Hub-Signature-256", hook.signature)

	response, err := sender.Do(req)
	if err != nil {
		return 0
	}

	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()

	return response.StatusCode
}

// signed sends one signed webhook of 25 KB, and fails without a 202.
func signed(t *testing.T, address, delivery string) {
	t.Helper()

	body := payload(25 << 10)
	sender := client(1)

	defer sender.CloseIdleConnections()

	began := time.Now()
	status := send(t.Context(), sender, address, request{body, sign(body), delivery, true})
	t.Logf("the signed webhook %q gets %d after %s", delivery, status, time.Since(began))

	if status != http.StatusAccepted {
		t.Error("want 202, got", status)
	}
}

// statuses counts the answers by status. 0 is a request without one.
type statuses struct {
	mu    sync.Mutex
	count map[int]int
}

func (s *statuses) add(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.count[status]++
}

// health asks the stand-in once, and says whether it answered.
func health(ctx context.Context, sender *http.Client, address string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+address+"/api/v1/system/health", http.NoBody)
	if err != nil {
		return false
	}

	response, err := sender.Do(req)
	if err != nil {
		return false
	}

	_ = response.Body.Close()

	return response.StatusCode == http.StatusOK
}

// probe asks the stand-in for the server's API ten times a second, until the returned
// function is called, which fails the test if an answer was missing.
func probe(t *testing.T, address string) func() {
	t.Helper()

	var (
		asking           sync.WaitGroup
		answered, failed int
		slowest          time.Duration
	)

	done := make(chan struct{})

	asking.Go(func() {
		sender := client(1)
		sender.Timeout = 2 * time.Second

		for {
			began := time.Now()

			if health(t.Context(), sender, address) {
				answered++
			} else {
				failed++
			}

			slowest = max(slowest, time.Since(began))

			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	})

	return func() {
		t.Helper()

		close(done)
		asking.Wait()
		t.Log("the stand-in answered", answered, "times, failed", failed, "times, slowest", slowest)

		if failed > 0 || answered == 0 {
			t.Error("the stand-in didn't answer")
		}
	}
}

// trickle sends head to address, and then tail one byte each second, and connects again
// after each end, until ctx ends. It counts the connections that write now, and those that
// the server closed.
func trickle(
	ctx context.Context, address, head, tail string, writing, closed *atomic.Int64,
) {
	var dialer net.Dialer

	dialer.Timeout = time.Second

	for ctx.Err() == nil {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			<-time.After(100 * time.Millisecond)

			continue
		}

		writing.Add(1)

		_, err = io.WriteString(conn, head)
		if err == nil && drip(ctx, conn, tail) {
			closed.Add(1)
		}

		writing.Add(-1)

		_ = conn.Close()
	}
}

// drip writes tail to conn, one byte each second and then its last one for ever. It
// returns true once the server closes conn, and false once ctx ends.
func drip(ctx context.Context, conn net.Conn, tail string) bool {
	for sent := 0; ctx.Err() == nil; sent++ {
		_, err := conn.Write([]byte{tail[min(sent, len(tail)-1)]})
		// The wait for an end of the connection is also the second between two bytes.
		err = errors.Join(err, conn.SetReadDeadline(time.Now().Add(time.Second)))
		if err == nil {
			_, err = conn.Read(make([]byte, 1))
		}

		if !errors.Is(err, os.ErrDeadlineExceeded) {
			return true
		}
	}

	return false
}

// name is a delivery ID.
func name(number int64) string { return "load-" + strconv.FormatInt(number, 10) }
