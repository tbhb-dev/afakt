// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// maxCalls is the most calls that run at once.
	maxCalls = 16
	// answerSlack is what the host waits past a method's own time limit, so that
	// the guest can say that its time ran out.
	answerSlack = time.Second
	// maxAbandoned is how many calls that nobody waits for are remembered, so
	// that their late answers are accepted. An answer to an older one ends the
	// session.
	maxAbandoned = 64
)

// Each error of Call that isn't a GuestError matches ErrNotSent or ErrNoAnswer.
var (
	// ErrNotSent is a call that never reached the guest, so it did nothing.
	ErrNotSent = errors.New("call not sent to the guest")
	// ErrNoAnswer is a call without a usable answer. Nobody knows whether the
	// guest did what it asked.
	ErrNoAnswer = errors.New("no answer from the guest")
	// ErrSessionEnded is a call that the end of its session cut off.
	ErrSessionEnded = errors.New("guest session ended")
)

// GuestError is the guest's answer to a call that failed. Its Message is text
// from the guest, which Error quotes.
type GuestError guestv1.Error

func (e *GuestError) Error() string {
	return fmt.Sprintf("guest error %d %s: %q", e.Code, e.Data.Reason, e.Message)
}

// method is what the host knows about one method: its time limit, and how to
// check its result.
type method struct {
	limit time.Duration
	check func(*wirecheck.Checker, []byte) error
}

// The time limits of the methods, which are the guest's defaults.
const (
	quick = time.Second
	start = 10 * time.Second
	long  = 10 * time.Minute
)

var methods = map[string]method{ //nolint:gochecknoglobals // a table that nothing changes
	"health":           {quick, result[guestv1.HealthResult]("HealthResult")},
	"syncClock":        {quick, result[guestv1.SyncClockResult]("SyncClockResult")},
	"container.create": {long, result[guestv1.ContainerCreateResult]("ContainerCreateResult")},
	"container.start":  {start, result[guestv1.ContainerStartResult]("ContainerStartResult")},
	"exec":             {start, result[guestv1.ExecResult]("ExecResult")},
	"attach":           {quick, result[guestv1.AttachResult]("AttachResult")},
	"signal":           {quick, result[guestv1.SignalResult]("SignalResult")},
	// Its grace period comes on top.
	"shutdown": {start, result[guestv1.ShutdownResult]("ShutdownResult")},
}

func result[T any](definition string) func(*wirecheck.Checker, []byte) error {
	return func(checker *wirecheck.Checker, data []byte) error {
		_, err := wirecheck.Decode[T](checker, definition, data)

		return err
	}
}

func newID(prefix string) string {
	// A ULID is what a TypeID has after its prefix, in upper case.
	id := strings.TrimPrefix(typeid.New(prefix, time.Now()), prefix+"_")

	return prefix + "_" + strings.ToUpper(id)
}

// Call runs one method in the guest, and decodes the answer into result, which
// may be nil. params is the method's generated type. The method's time limit,
// or ctx, ends the wait, and the guest is then told to cancel the call. At most
// 16 calls run at once, and the next one waits within its time limit.
//
//nolint:cyclop // one branch for each way that a call can end
func (c *Control) Call(ctx context.Context, name string, params, result any) error {
	known, ok := methods[name]
	if !ok {
		return fmt.Errorf("%w: unknown method %q", ErrNotSent, name)
	}

	ctx, cancel := context.WithTimeout(ctx, known.wait(params))
	defer cancel()

	callID := newID("c")

	request, err := encode(callID, name, params)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotSent, err)
	}

	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrNotSent, ctx.Err())
	case <-c.done:
		return fmt.Errorf("%w: %w", ErrNotSent, ErrSessionEnded)
	}

	waiting := c.expect(callID, name, known)

	select {
	case c.outbox <- request:
	case <-ctx.Done():
		c.forget(callID)

		return fmt.Errorf("%w: %w", ErrNotSent, ctx.Err())
	case <-c.done:
		return fmt.Errorf("%w: %w", ErrNotSent, ErrSessionEnded)
	}

	select {
	case got := <-waiting.answer:
		return c.finish(got, params, result)
	case <-ctx.Done():
		c.abandon(callID)
	case <-c.done:
	}

	// An answer that's already here counts.
	select {
	case got := <-waiting.answer:
		return c.finish(got, params, result)
	default:
		return fmt.Errorf("%w: %w", ErrNoAnswer, cmp.Or(ctx.Err(), ErrSessionEnded))
	}
}

// wait is how long the host waits for the answer to a call with params.
func (m method) wait(params any) time.Duration {
	limit := m.limit + answerSlack
	if shutdown, ok := params.(guestv1.ShutdownParams); ok && shutdown.GraceMs != nil {
		limit += time.Duration(*shutdown.GraceMs) * time.Millisecond
	}

	return limit
}

// expect makes the place for the answer, before the request leaves.
func (c *Control) expect(callID, name string, known method) *call {
	waiting := &call{method: known, answer: make(chan answer, 1)}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.pending[callID] = waiting
	if name == "container.start" {
		c.starts[callID] = true
	}

	return waiting
}

// forget drops a call that the guest never got.
func (c *Control) forget(callID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.pending, callID)
	delete(c.starts, callID)
}

// abandon tells the guest to cancel a call that nobody waits for anymore,
// unless its answer is here already.
func (c *Control) abandon(callID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, open := c.pending[callID]; !open {
		return
	}

	c.abandoned = append(c.abandoned, callID)
	if len(c.abandoned) > maxAbandoned {
		delete(c.pending, c.abandoned[0]) // gone already, if it was answered
		c.abandoned = c.abandoned[1:]
	}

	// Beside the caller, who mustn't wait for a guest that's slow to read. The
	// id is the host's own, so it needs no escaping.
	notice := `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":"` + callID + `"}}`

	go func() {
		select {
		case c.outbox <- []byte(notice):
		case <-c.done:
		}
	}()
}

// finish decodes an answer. A command's streams have to follow it.
func (c *Control) finish(got answer, params, result any) error {
	err := got.into(result)
	if err == nil {
		c.awaitStreams(params)
	}

	return err
}

func (a answer) into(result any) error {
	if a.err == nil && result != nil {
		err := json.Unmarshal(a.result, result)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrNoAnswer, err)
		}
	}

	return a.err
}

// encode makes the request, within the size of one message.
func encode(callID, name string, params any) ([]byte, error) {
	var message []byte

	body, err := json.Marshal(params)
	if err == nil {
		message, err = json.Marshal(guestv1.Request{
			Jsonrpc: guestv1.VersionN20, Id: callID, Method: name, Params: body,
		})
	}

	if err == nil && len(message) > shared.MaxMessage {
		err = fmt.Errorf("%w: message of %d bytes", shared.ErrMalformed, len(message))
	}

	return message, err
}
