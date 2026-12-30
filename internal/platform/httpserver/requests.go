// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"sync"
)

// Requests counts the work that a program waits for after SIGHUP, and closes admission at
// the first quiet moment after Drain. Servers can share one. The zero value is ready.
type Requests struct {
	mu      sync.Mutex
	running int
	onZero  func() // From the first Drain, and never changed after that.
	closed  bool
}

// Begin records one unit of work. It returns false once Drain has closed
// admission, and the caller then has to refuse the work. The caller defers the
// returned function, which ends the work and counts only once.
func (r *Requests) Begin() (func(), bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return func() {}, false
	}

	r.running++

	return sync.OnceFunc(func() { r.change(-1, nil) }), true
}

// Running returns how much work is active.
func (r *Requests) Running() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.running
}

// Drain closes admission and calls onZero as soon as no work is active, which can
// be at once. Until then, new work can still begin. Only the first call counts.
func (r *Requests) Drain(onZero func()) { r.change(0, onZero) }

// admit checks admission without adding work that would delay Drain.
func (r *Requests) admit() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return !r.closed
}

// change closes admission in the same step that finds no active work, so that
// nothing can begin between the two.
func (r *Requests) change(running int, onZero func()) {
	r.mu.Lock()

	r.running += running
	if r.onZero == nil {
		r.onZero = onZero
	}

	quiet := r.onZero != nil && r.running == 0 && !r.closed
	r.closed = r.closed || quiet

	r.mu.Unlock()

	if quiet {
		r.onZero()
	}
}

// gate has every request of one server, also those that Requests doesn't count. Once the
// server is asked to stop, it lets no more in.
type gate struct {
	mu      sync.Mutex
	running int
	stopped bool
	begun   chan struct{} // Closed once stopped.
	idle    chan struct{} // Closed once stopped and no request runs.
}

func newGate() *gate {
	created := new(gate)
	created.begun, created.idle = make(chan struct{}), make(chan struct{})

	return created
}

// enter lets a request in, unless the server stops. The caller defers the returned function.
func (g *gate) enter() (func(), bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.stopped {
		return nil, false
	}

	g.running++

	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()

		g.running--
		g.settle()
	}, true
}

// stop lets no more requests in, and returns what gets closed once none runs. Only the
// first call counts.
func (g *gate) stop() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.stopped {
		g.stopped = true
		close(g.begun)
		g.settle()
	}

	return g.idle
}

// stopping returns what gets closed once the server is asked to stop.
func (g *gate) stopping() <-chan struct{} { return g.begun }

type stoppingKey struct{} // Holds the channel of Stopping.

// Stopping returns a channel that closes when the stop begins of the Server whose request has
// the context ctx. A handler that waits, such as for a report's answer or for more output,
// also waits for it, and then answers. ctx doesn't end then, so a save that has begun isn't
// cut off. Requests.Drain doesn't close it. For any other context it returns nil, which never
// closes.
func Stopping(ctx context.Context) <-chan struct{} {
	stopping, _ := ctx.Value(stoppingKey{}).(<-chan struct{})

	return stopping
}

// settle closes idle. Once stopped, the number only goes down, so it reaches 0 once.
func (g *gate) settle() {
	if g.stopped && g.running == 0 {
		close(g.idle)
	}
}
