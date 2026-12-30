// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package safego runs a call so that a panic in any of its goroutines becomes
// an error instead of ending the process.
package safego

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// ErrPanic reports that a goroutine of a call panicked.
var ErrPanic = errors.New("panic")

type call struct {
	running  sync.WaitGroup
	panicked atomic.Bool
	stop     context.CancelFunc
}

type callKey struct{}

// Run calls task on a goroutine of its own, and waits until it and every
// goroutine that it started with Go have returned, or until ctx ends. It then
// ignores what the task still does. A panic ends the context of the task, and
// Run returns ErrPanic.
//
//nolint:ireturn // The result has the type that the caller chose.
func Run[T any](ctx context.Context, task func(context.Context) (T, error)) (T, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	current := &call{running: sync.WaitGroup{}, panicked: atomic.Bool{}, stop: stop}
	ctx = context.WithValue(ctx, callKey{}, current)

	var (
		result, none T
		failure      error
	)

	Go(ctx, func() { result, failure = task(ctx) })

	ended := make(chan struct{})

	go func() {
		current.running.Wait()
		close(ended)
	}()

	select {
	case <-ended:
	case <-ctx.Done():
	}

	if current.panicked.Load() {
		return none, ErrPanic
	}

	select {
	case <-ended:
		return result, failure
	default:
		return none, fmt.Errorf("stop waiting: %w", ctx.Err())
	}
}

// Go runs task on a goroutine of the call that ctx belongs to. It panics if ctx
// doesn't come from Run. The log gets only the place of a panic in the task,
// because the value of a panic can hold a secret.
func Go(ctx context.Context, task func()) {
	current, ok := ctx.Value(callKey{}).(*call)
	if !ok {
		panic("safego.Go needs a context from safego.Run")
	}

	current.running.Go(func() {
		defer func() {
			if recover() == nil {
				return
			}

			current.panicked.Store(true)
			current.stop()
			slog.ErrorContext(ctx, "recovered a panic", "place", Place())
		}()

		task()
	})
}

// maxDepth is enough frames to reach the panic from the deferred function.
const maxDepth = 32

// Place names the first function outside the runtime below the panic. Only a
// deferred function that recovers the panic may call it.
func Place() string {
	callers := make([]uintptr, maxDepth)
	frames := runtime.CallersFrames(callers[:runtime.Callers(1, callers)])
	panicking := false

	for {
		frame, more := frames.Next()
		if panicking && !strings.HasPrefix(frame.Function, "runtime.") {
			return fmt.Sprintf("%s (%s:%d)", frame.Function, frame.File, frame.Line)
		}

		panicking = panicking || frame.Function == "runtime.gopanic"

		if !more {
			return "unknown"
		}
	}
}
