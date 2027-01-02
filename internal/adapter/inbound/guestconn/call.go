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
	"go.tbhb.dev/afakt/internal/support/idbytes"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// maxCalls is the most calls that run at once. Calls of health are counted
	// on their own, with the same limit.
	maxCalls = 16
	// answerSlack is what the host waits past a method's own time limit, so that
	// the guest can say that its time ran out.
	answerSlack = time.Second
)

// Each error of Call that isn't a GuestError matches ErrNotSent or ErrNoAnswer, but
// for those of a Diff whose transfer failed.
var (
	// ErrNotSent is a call that never reached the guest, so it did nothing.
	ErrNotSent = errors.New("call not sent to the guest")
	// ErrNoAnswer is a call without a usable answer. Nobody knows whether the
	// guest did what it asked.
	ErrNoAnswer = errors.New("no answer from the guest")
	// ErrSessionEnded is a call that the end of its session cut off.
	ErrSessionEnded = errors.New("guest session ended")

	errParams = errors.New("not the params of the method")
)

// GuestError is the guest's answer to a call that failed. Its Reason and Message
// are text from the guest, which Error quotes.
type GuestError guestv1.Error

func (e *GuestError) Error() string {
	return fmt.Sprintf("guest error %d %q: %q", e.Code, e.Data.Reason, e.Message)
}

// method is what the host knows about one method: its time limit, and how to
// check its result. A limit of 0 is none.
type method struct {
	limit time.Duration
	check func(*wirecheck.Checker, []byte) error
}

// The time limits of the methods, which are the guest's defaults. The other
// methods wait for a paused guest.
const (
	quick    = time.Second
	quickest = 5 * time.Second
	save     = 10 * time.Second
)

// The methods that check a repository out, and that make a patch of it.
const methodCheckout, methodDiff = "workspace.checkout", "workspaceDiff"

var methods = map[string]method{ //nolint:gochecknoglobals // a table that nothing changes
	"health":           {quick, result[guestv1.HealthResult]("HealthResult")},
	"syncClock":        {quick, result[guestv1.SyncClockResult]("SyncClockResult")},
	"container.create": {0, result[guestv1.ContainerCreateResult]("ContainerCreateResult")},
	"container.start":  {0, result[guestv1.ContainerStartResult]("ContainerStartResult")},
	// The guest ends a checkout at its time limit, and answers once it has.
	methodCheckout: {
		0, result[guestv1.WorkspaceCheckoutResult]("WorkspaceCheckoutResult"),
	},
	methodDiff: {
		0,
		result[guestv1.WorkspaceDiffResult]("WorkspaceDiffResult"),
	}, // Diff has a limit.
	"exec":   {0, result[guestv1.ExecResult]("ExecResult")},
	"attach": {0, result[guestv1.AttachResult]("AttachResult")},
	"signal": {0, result[guestv1.SignalResult]("SignalResult")},
	// Its grace period comes on top.
	"shutdown": {save, result[guestv1.ShutdownResult]("ShutdownResult")},
}

func result[T any](definition string) func(*wirecheck.Checker, []byte) error {
	return func(checker *wirecheck.Checker, data []byte) error {
		_, err := wirecheck.Decode[T](checker, definition, data)

		return err
	}
}

func newID(prefix string) string {
	// A ULID is what a TypeID has after its prefix, in upper case.
	return prefix + "_" + strings.ToUpper(typeid.Suffix(time.Now(), idbytes.New()))
}

// Call runs one method in the guest, and decodes the answer into result, which
// may be nil. params is the method's generated type. ctx, the end of the
// session, or the time limit of health, syncClock, or shutdown ends the wait.
// If ctx ends while a sent exec, workspace.checkout or workspaceDiff still needs an
// answer, the host tells the guest to cancel it. At most 16 calls run at once,
// beside 16 of health and any shutdown. A canceled one counts until its notice is
// written.
//
// The params of workspaceDiff are a Diff, which also says where the patch goes.
func (c *Control) Call(ctx context.Context, name string, params, result any) error {
	if name != methodDiff {
		return c.call(ctx, name, params, result)
	}

	diff, fits := params.(Diff)
	answer, given := result.(*guestv1.WorkspaceDiffResult)

	if !fits || !given && result != nil {
		return fmt.Errorf("%w: %w", ErrNotSent, errParams)
	}

	if !given {
		answer = new(guestv1.WorkspaceDiffResult)
	}

	return c.diff(ctx, diff, answer)
}

// call is Call for the generated type of params.
//
//nolint:cyclop // one branch for each way that a call can end
func (c *Control) call(ctx context.Context, name string, params, result any) error {
	known, ok := methods[name]
	if !ok {
		return fmt.Errorf("%w: unknown method %q", ErrNotSent, name)
	}

	if limit := known.wait(params); limit > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}

	callID := newID("c")

	request, err := c.encode(callID, name, params)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotSent, err)
	}

	slots := c.slotsFor(name)
	noticeQueued := false

	select {
	case slots <- struct{}{}:
		defer func() {
			if !noticeQueued {
				<-slots
			}
		}()
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrNotSent, ctx.Err())
	case <-c.done:
		return fmt.Errorf("%w: %w", ErrNotSent, ErrSessionEnded)
	}

	waiting := c.expect(callID, params, known)

	select {
	case c.outbox <- request:
	case <-ctx.Done():
		return c.forget(callID, ctx.Err())
	case <-c.done:
		return c.forget(callID, ErrSessionEnded)
	}

	select {
	case got := <-waiting.answer:
		return c.finish(got, params, result)
	case <-ctx.Done():
		noticeQueued = c.abandon(callID, name)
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

// slotsFor is where a call of name takes its slot, so that commands that wait
// don't hold up health or shutdown.
func (c *Control) slotsFor(name string) chan struct{} {
	switch name {
	case "health":
		return c.checks
	case "shutdown":
		return make(chan struct{}, 1) // its own, so without a limit
	default:
		return c.slots
	}
}

// wait is how long the host waits for the answer to a call with params, or 0
// for as long as it takes.
func (m method) wait(params any) time.Duration {
	if m.limit == 0 {
		return 0
	}

	limit := m.limit

	switch params := params.(type) {
	case guestv1.ShutdownParams:
		if params.GraceMs != nil {
			limit += time.Duration(*params.GraceMs) * time.Millisecond
		}
	case guestv1.SyncClockParams:
		if params.UnderscoreMeta != nil && params.UnderscoreMeta.TimeoutMs != nil {
			if ms := *params.UnderscoreMeta.TimeoutMs; ms > 0 &&
				ms <= int(quickest/time.Millisecond) {
				limit = time.Duration(ms) * time.Millisecond
			}
		}
	}

	return limit + answerSlack
}

// expect makes the place for the answer, before the request leaves.
func (c *Control) expect(callID string, params any, known method) *call {
	waiting := &call{method: known, answer: make(chan answer, 1)}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.pending[callID] = waiting
	if start, ok := params.(guestv1.ContainerStartParams); ok {
		c.starts[callID] = start.Name
	}

	return waiting
}

// forget drops a call that the guest never got, and returns the call's error.
func (c *Control) forget(callID string, why error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.pending, callID)
	delete(c.starts, callID)

	return fmt.Errorf("%w: %w", ErrNotSent, why)
}

// abandon moves a sent call that nobody waits for into abandoned so one late
// answer is accepted. It reports whether the writer takes over its slot to
// cancel an exec, a checkout or a diff that still needs an answer.
func (c *Control) abandon(callID, name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, open := c.pending[callID]
	if open {
		delete(c.pending, callID)
		c.abandoned.add(callID)
	}

	if !open || name != "exec" && name != methodCheckout && name != methodDiff {
		return false
	}

	// There is room because each notice holds the slot of its call.
	// The id is the host's own, so it needs no escaping.
	c.cancels <- []byte(
		`{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":"` + callID + `"}}`,
	)

	return true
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

// check refuses what the guest would, for the methods that the host checks. It
// has to check container.create first, because a private key beside the
// certificate must never reach the guest.
func check(name string, params any) error {
	var (
		fits = true
		err  error
	)

	switch name {
	case "container.create":
		var create guestv1.ContainerCreateParams

		create, fits = params.(guestv1.ContainerCreateParams)
		err = guestrules.ContainerCreate(create)
	case methodCheckout:
		var checkout guestv1.WorkspaceCheckoutParams

		checkout, fits = params.(guestv1.WorkspaceCheckoutParams)
		err = guestrules.WorkspaceCheckout(checkout)
	}

	if !fits {
		return errParams
	}

	return err
}

// encode makes the request, within the size of one message. It checks the params
// of container.create and of workspace.checkout.
func (c *Control) encode(callID, name string, params any) ([]byte, error) {
	var message []byte

	body, err := json.Marshal(params)
	if err == nil {
		err = check(name, params)
	}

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
