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

func methods() map[string]method {
	return map[string]method{
		"health":    {time.Second, result[guestv1.HealthResult]("HealthResult")},
		"syncClock": {time.Second, result[guestv1.SyncClockResult]("SyncClockResult")},
	}
}

func result[T any](definition string) func(*wirecheck.Checker, []byte) error {
	return func(checker *wirecheck.Checker, data []byte) error {
		_, err := wirecheck.Decode[T](checker, definition, data)

		return err
	}
}

// Call runs one method in the guest, and decodes the answer into result, which
// may be nil. params is the method's generated type. The method's time limit,
// or ctx, ends the wait. At most 16 calls run at once, and the next one waits
// within its time limit.
func (c *Control) Call(ctx context.Context, name string, params, result any) error {
	known, ok := methods()[name]
	if !ok {
		return fmt.Errorf("%w: unknown method %q", ErrNotSent, name)
	}

	ctx, cancel := context.WithTimeout(ctx, known.limit+answerSlack)
	defer cancel()

	// A ULID is what a TypeID has after its prefix, in upper case.
	callID := "c_" + strings.ToUpper(strings.TrimPrefix(typeid.New("c", time.Now()), "c_"))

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

	waiting := &call{method: known, answer: make(chan answer, 1)}

	return c.exchange(ctx, callID, request, waiting, result)
}

// exchange sends the request and waits for its answer.
func (c *Control) exchange(
	ctx context.Context, callID string, request []byte, waiting *call, result any,
) error {
	c.mu.Lock()
	c.pending[callID] = waiting
	c.mu.Unlock()

	select {
	case c.outbox <- request:
	case <-ctx.Done():
		return c.forget(callID, ctx.Err())
	case <-c.done:
		return c.forget(callID, ErrSessionEnded)
	}

	select {
	case got := <-waiting.answer:
		return got.into(result)
	case <-ctx.Done():
	case <-c.done:
	}

	// An answer that's already here counts.
	select {
	case got := <-waiting.answer:
		return got.into(result)
	default:
		return fmt.Errorf("%w: %w", ErrNoAnswer, cmp.Or(ctx.Err(), ErrSessionEnded))
	}
}

// forget drops a call that the guest never saw.
func (c *Control) forget(callID string, why error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.pending, callID)

	return fmt.Errorf("%w: %w", ErrNotSent, why)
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
