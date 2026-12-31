// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"
)

const (
	endEvent  = "end"
	stopLimit = 9 * time.Second // On the fake clock of a bubble.
)

// pipes is a listener in memory, so that the server runs on the fake clock of a bubble.
type pipes struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case conn := <-p.conns:
		return conn, nil
	case <-p.closed:
		return nil, net.ErrClosed
	}
}

func (p *pipes) Close() error {
	p.once.Do(func() { close(p.closed) })

	return nil
}

func (*pipes) Addr() net.Addr { return &net.UnixAddr{Name: "pipes", Net: "unix"} }

// get sends GET path with the a number, and returns the status and the body of a whole
// answer, or 0.
func (p *pipes) get(path string, number int) (int, string) {
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()

	select {
	case p.conns <- server:
	case <-p.closed:
		return 0, ""
	}

	_, err := io.WriteString(client, "GET "+path+" HTTP/1.1\r\nHost: a\r\nId: "+
		strconv.Itoa(number)+"\r\n\r\n")
	if err != nil {
		return 0, ""
	}

	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		return 0, ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, ""
	}

	return response.StatusCode, string(body)
}

// sent is one request of a world, and what became of it.
type sent struct {
	release  chan struct{}
	answered chan string // The body of a whole answer with status 200, or else the status.
	released bool
}

// world is a running server, and what a test does to it.
type world struct {
	run      *rapid.T
	listener *pipes
	requests *Requests
	asked    <-chan struct{} // Closed at the server's request to stop.
	cancel   context.CancelFunc
	ended    chan time.Time

	mu      sync.Mutex
	started map[int]bool // The requests whose handlers have begun.
	all     []*sent

	stoppedAt time.Time // Zero until the request to stop.
}

// handle waits for the release of its request, and if it obeys, also for the end of its
// context.
func (state *world) handle(obeys bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		number, _ := strconv.Atoi(request.Header.Get("Id"))

		state.mu.Lock()
		state.started[number] = true
		release := state.all[number].release
		state.mu.Unlock()

		var cut <-chan struct{}
		if obeys {
			cut = request.Context().Done()
		}

		select {
		case <-release:
			_, _ = io.WriteString(writer, "done")
		case <-cut:
		}
	}
}

func newWorld(run *rapid.T) *world {
	state := new(world)
	state.run, state.requests, state.started = run, new(Requests), map[int]bool{}
	state.listener = &pipes{
		conns: make(chan net.Conn), closed: make(chan struct{}), once: sync.Once{},
	}
	state.ended = make(chan time.Time, 1)
	ctx, cancel := context.WithCancel(context.Background())
	state.asked, state.cancel = ctx.Done(), cancel

	mux := http.NewServeMux()
	mux.HandleFunc("GET /obeys", state.handle(true))
	mux.HandleFunc("GET /ignores", state.handle(false))

	server := New(slog.New(slog.DiscardHandler), mux, Options{
		Caller:   func(*http.Request) (Caller, bool) { return Caller{Actor: "one"}, true },
		Requests: state.requests, StopLimit: stopLimit,
		HeaderTimeout: time.Hour, ReadTimeout: time.Hour, WriteTimeout: time.Hour,
		IdleTimeout: time.Hour,
	})
	server.started, server.listeners = true, []net.Listener{state.listener}

	go func() {
		err := server.Run(ctx)
		if err != nil && !errors.Is(err, ErrStopLimit) {
			run.Errorf("Run: %v", err)
		}

		state.ended <- time.Now()
	}()

	return state
}

// observe waits until nothing moves, and notes a request to stop.
func (state *world) observe() {
	synctest.Wait()

	select {
	case <-state.asked:
		if state.stoppedAt.IsZero() {
			state.stoppedAt = time.Now()
		}
	default:
	}
}

// begin sends a request. No handler may start after the stop, and before it one has to.
func (state *world) begin(path string) {
	stopped := !state.stoppedAt.IsZero()
	request := &sent{release: make(chan struct{}), answered: make(chan string, 1), released: false}

	state.mu.Lock()
	number := len(state.all)
	state.all = append(state.all, request)
	state.mu.Unlock()

	go func() {
		status, body := state.listener.get(path, number)
		if status != http.StatusOK {
			body = strconv.Itoa(status)
		}

		request.answered <- body
	}()

	state.observe()

	state.mu.Lock()
	started := state.started[number]
	state.mu.Unlock()

	if started == stopped {
		state.run.Fatalf("after the stop %t: the handler started %t", stopped, started)
	}

	if !stopped {
		return
	}

	// 503 while the server waits, and no connection once it has ended.
	select {
	case got := <-request.answered:
		if got != "503" && got != "0" {
			state.run.Fatalf("a request after the stop got %q", got)
		}
	default:
		state.run.Fatal("a request after the stop has no answer")
	}
}

// end lets one of the handlers that wait return. Within the limit, its answer arrives whole.
func (state *world) end() {
	var waiting []*sent

	state.mu.Lock()
	for number, request := range state.all {
		if state.started[number] && !request.released {
			waiting = append(waiting, request)
		}
	}
	state.mu.Unlock()

	if len(waiting) == 0 {
		return
	}

	request := rapid.SampledFrom(waiting).Draw(state.run, "which")
	inTime := state.stoppedAt.IsZero() || time.Since(state.stoppedAt) < stopLimit
	request.released = true
	close(request.release)
	state.observe()

	if !inTime {
		return
	}

	select {
	case got := <-request.answered:
		if got != "done" {
			state.run.Fatalf("a request that ended in time got %q", got)
		}
	default:
		state.run.Fatal("a request that ended in time has no answer")
	}
}

// check fails if the server runs longer than its limit allows after the stop.
func (state *world) check() {
	late := !state.stoppedAt.IsZero() && time.Since(state.stoppedAt) > stopLimit+cleanup
	if late && len(state.ended) == 0 {
		state.run.Fatalf("the server runs %s after the stop", time.Since(state.stoppedAt))
	}
}

// finish stops the server, unless something has, and checks that it ends within its limit.
func (state *world) finish() {
	state.cancel()
	state.observe()

	time.Sleep(time.Until(state.stoppedAt.Add(stopLimit + cleanup)))
	synctest.Wait()

	select {
	case at := <-state.ended:
		if after := at.Sub(state.stoppedAt); after > stopLimit+cleanup {
			state.run.Fatalf("the server ended %s after the stop", after)
		}
	default:
		state.run.Fatal("the server didn't end within its limit")
	}

	// The handlers that ignore their context end with the test.
	for _, request := range state.all {
		if !request.released {
			close(request.release)
		}
	}

	synctest.Wait()
}

// Safety: no request starts after the stop. Liveness: the server ends within its limit,
// whatever its handlers do, after any order of begins, ends, a stop, and a drain.
func TestLifecycle(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := rapid.SliceOfN(rapid.SampledFrom([]string{
			"/obeys", "/ignores", endEvent, "stop", "drain", "wait",
		}), 1, 20).Draw(run, "events")

		rapid.SyncTest(run, func(run *rapid.T) {
			state := newWorld(run)
			// Also after a failure, so that the bubble can end.
			defer state.cancel()

			for _, event := range events {
				switch event {
				case endEvent:
					state.end()
				case "stop":
					state.cancel()
				case "drain":
					state.requests.Drain(state.cancel)
				case "wait":
					time.Sleep(stopLimit / 2)
				default:
					state.begin(event)
				}

				state.observe()
				state.check()
			}

			state.finish()
		})
	})
}
