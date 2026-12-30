// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package webhooks_test loads the receiver of GitHub's webhooks, which runs in a process of
// its own. Run it by name, on Linux:
//
//	bazelisk test //test/perf/webhooks:webhooks_test --test_output=all --test_arg=-test.v
package webhooks_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// maxBody is the receiver's limit for a body. A body over it is refused unread, so the
// checks send one byte less.
const maxBody = 2 << 20

// run starts the server, and sends it one signed webhook before the check.
func run(t *testing.T) server {
	t.Helper()

	secret := filepath.Join(t.TempDir(), "webhook-secret")

	err := os.WriteFile(secret, []byte(key+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	found := start(t, secret)
	signed(t, found.webhooks, "first")

	return found
}

// A hundred clients at once send bodies just under the limit with a wrong signature.
func TestForgedBodies(t *testing.T) {
	t.Parallel() // One at a time, because the target sets -test.parallel=1.

	for _, test := range []struct {
		name     string
		declared bool
	}{{"with Content-Length", true}, {"without Content-Length", false}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			forged(t, test.declared)
		})
	}
}

func forged(t *testing.T, declared bool) {
	t.Helper()

	const clients, length = 100, 30 * time.Second

	target := run(t)
	body := payload(maxBody - 1)
	grown := growth(t, target.pid)
	answers := &statuses{mu: sync.Mutex{}, count: map[int]int{}}
	answered := probe(t, target.api)
	sender := client(clients)

	var sending sync.WaitGroup

	for deadline, sent := time.Now().Add(length), 0; sent < clients; sent++ {
		sending.Go(func() {
			for time.Now().Before(deadline) {
				answers.add(send(t.Context(), sender, target.webhooks,
					request{body, "sha256=00", "forged", declared}))
			}
		})
	}

	sending.Wait()
	answered()
	sender.CloseIdleConnections()
	t.Log("answers by status:", answers.count)

	// 401 shows that the receiver read a whole body.
	if answers.count[http.StatusUnauthorized] < clients || answers.count[http.StatusAccepted] > 0 {
		t.Error("the bodies weren't read and refused")
	}

	signed(t, target.webhooks, "after")

	if got := grown(); got >= 100*mebibyte {
		t.Error("the memory grew by", got, "bytes")
	}
}

// Signed webhooks arrive at ten times the rate.
func TestSignedFlood(t *testing.T) {
	t.Parallel() // One at a time, because the target sets -test.parallel=1.

	const perSecond, seconds, workers = 1000, 10, 100

	target := run(t)
	body := payload(25 << 10)
	signature := sign(body)
	grown := growth(t, target.pid)
	answers := &statuses{mu: sync.Mutex{}, count: map[int]int{}}
	answered := probe(t, target.api)
	sender := client(workers)
	limit := rate.NewLimiter(perSecond, 1)

	ctx, cancel := context.WithTimeout(t.Context(), seconds*time.Second)
	defer cancel()

	var (
		sending sync.WaitGroup
		number  atomic.Int64
	)

	began := time.Now()

	for range workers {
		sending.Go(func() {
			for limit.Wait(ctx) == nil {
				delivery := name(number.Add(1))
				answers.add(send(ctx, sender, target.webhooks,
					request{body, signature, delivery, true}))
			}
		})
	}

	sending.Wait()

	took := time.Since(began)

	answered()
	sender.CloseIdleConnections()
	grown()

	_, count := target.stop(t)
	accepted := answers.count[http.StatusAccepted]
	refused := answers.count[http.StatusServiceUnavailable]
	t.Log(number.Load(), "sent in", took, "answers by status:", answers.count, "events:", count)

	// The rate has a burst of 100, and then 100 each second.
	if most := 100 + int(100*took.Seconds()) + 1; accepted > most || refused == 0 ||
		accepted+refused != int(number.Load()) || count != accepted+1 {
		t.Errorf("accepted %d of at most %d, refused %d, events %d", accepted, most, refused, count)
	}
}

// A thousand clients each send one byte every second, slow headers and then slow bodies.
func TestSlowClients(t *testing.T) {
	t.Parallel() // One at a time, because the target sets -test.parallel=1.

	const long = "Content-Length: 1000\r\nX-Hub-Signature-256: sha256=00\r\n\r\n"

	for _, test := range []struct{ name, head, tail string }{
		{"headers", hook, "X-Slow: a"},
		{"bodies", hook + long, "a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			slow(t, test.head, test.tail)
		})
	}
}

func slow(t *testing.T, head, tail string) {
	t.Helper()

	const clients = 1000

	target := run(t)
	grown := growth(t, target.pid)
	ctx, leave := context.WithCancel(t.Context())

	var (
		sending         sync.WaitGroup
		writing, closed atomic.Int64
	)

	defer sending.Wait()
	defer leave()

	for range clients {
		sending.Go(func() { trickle(ctx, target.webhooks, head, tail, &writing, &closed) })
	}

	answered := probe(t, target.api)

	time.Sleep(20 * time.Second)
	answered()
	t.Log(writing.Load(), "clients write now, and the server closed", closed.Load(), "connections")

	if closed.Load() < 100 || writing.Load() < clients/2 {
		t.Error("the clients don't press on the server")
	}

	leave()
	sending.Wait()
	signed(t, target.webhooks, "after")
	grown()
}

// The context of Run ends during a flood of unsigned and slow requests.
func TestStopDuringFlood(t *testing.T) {
	t.Parallel() // One at a time, because the target sets -test.parallel=1.

	const clients = 100

	target := run(t)
	ctx, leave := context.WithCancel(t.Context())

	var (
		sending         sync.WaitGroup
		writing, closed atomic.Int64
		unsigned        atomic.Int64
	)

	defer sending.Wait()
	defer leave()

	sender := client(clients)

	for index := range clients {
		sending.Go(func() {
			for ctx.Err() == nil {
				unsignedRequest := request{[]byte("{}"), "", "unsigned", true}
				if send(ctx, sender, target.webhooks, unsignedRequest) != 0 {
					unsigned.Add(1)
				} else {
					<-time.After(10 * time.Millisecond)
				}
			}
		})

		head, tail := hook, "X-Slow: a"
		if index%2 == 0 {
			head, tail = hook+"Content-Length: 1000\r\nX-Hub-Signature-256: sha256=00\r\n\r\n", "a"
		}

		sending.Go(func() { trickle(ctx, target.webhooks, head, tail, &writing, &closed) })
	}

	time.Sleep(5 * time.Second)

	answered, open := unsigned.Load(), writing.Load()
	t.Logf("%d unsigned requests answered, %d slow ones open, %d closed",
		answered, open, closed.Load())

	took, _ := target.stop(t)
	t.Log("Run returned after", took)

	if took >= 10*time.Second || answered == 0 || open == 0 {
		t.Error("want a flood, and Run's return within 10 seconds:", took)
	}
}
