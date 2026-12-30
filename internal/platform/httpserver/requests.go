// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"net/http"
	"sync"
)

// Requests counts active work and closes admission at the first quiet moment
// after Drain. A route that stays open without work, such as a watch, has to stay
// out of the count.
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

// AdmitReport checks admission without adding work that would delay Drain.
// The supervisor link waits for admitted saves before the store closes.
func (r *Requests) AdmitReport() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return !r.closed
}

// Count counts the requests that next handles. It answers 503 once admission is
// closed.
func (r *Requests) Count(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		end, ok := r.Begin()
		defer end()

		if !ok {
			// Without this, net/http reads the body before it sends the answer.
			writer.Header().Set("Connection", "close")
			http.Error(writer, "the server is about to stop, so try again shortly", unavailable)

			return
		}

		next.ServeHTTP(writer, request)
	})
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
