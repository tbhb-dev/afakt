// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	giveUp, readControl, execute, signalCall, fillWindow = "give up", "read", "exec", "signal", "fill window"
	// A request with a one-byte argument, including the four-byte length.
	smallExecSize = 4 + len(`{"jsonrpc":"2.0","id":"c_00000000000000000000000000",`+
		`"method":"exec","params":["a"]}`)
	// The last of 16 requests uses the rest of the 64 KiB stream window.
	lastArgumentSize = (64 << 10) - 16*smallExecSize + 1
)

type cancelTurn struct {
	step  string
	times int
}

// A sent exec gets one notice after its request. Its slot stays occupied during
// a slow write, while the caller leaves at once. Other calls get no notice.
func TestCancelNotices(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		turns := rapid.SliceOfN(rapid.Custom(func(run *rapid.T) cancelTurn {
			return cancelTurn{
				rapid.SampledFrom([]string{execute, giveUp, readControl, signalCall, "health"}).
					Draw(run, "step"),
				rapid.IntRange(1, 20).Draw(run, "times"),
			}
		}), 4, 20).Draw(run, "turns")

		var wrong string

		synctest.Test(t, func(t *testing.T) { wrong = playCancels(t, turns) })

		if wrong != "" {
			run.Log(wrong)
			run.Fatal("wrong cancellation behavior")
		}
	})
}

type cancelCaller struct {
	leave context.CancelFunc
	done  chan error
}

// cancelTrace has callers that come and go, and a guest that only reads one
// message per permit.
type cancelTrace struct {
	*guest

	callers  []cancelCaller
	reads    chan struct{}
	messages [][]byte
	sent     int
}

func (c *cancelTrace) read() {
	for range c.reads {
		message, err := shared.ReadMessage(c.from)
		if err != nil {
			return
		}

		c.messages = append(c.messages, message)
	}
}

func (c *cancelTrace) step(ctx context.Context, step string) string {
	switch step {
	case readControl:
		c.reads <- struct{}{}
	case giveUp:
		return c.cancelFirst()
	default:
		method, size := step, 1
		switch step {
		case fillWindow:
			method, size = execute, lastArgumentSize
		case signalCall, "health":
			size = 40 << 10 // Two requests of this size stall the writer.
		}

		ctx, cancel := context.WithCancel(ctx)
		params := []string{strings.Repeat("a", size)}
		c.callers = append(c.callers, cancelCaller{cancel, c.call(ctx, method, params)})
	}

	synctest.Wait()

	return ""
}

func (c *cancelTrace) cancelFirst() string {
	if len(c.callers) == 0 {
		return ""
	}

	first := c.callers[0]
	c.callers = c.callers[1:]

	first.leave()
	synctest.Wait()

	select {
	case err := <-first.done:
		switch {
		case errors.Is(err, guestconn.ErrNoAnswer):
			c.sent++
		case !errors.Is(err, guestconn.ErrNotSent):
			return fmt.Sprint("unexpected call result: ", err)
		}
	default:
		return "a caller still waits after canceling"
	}

	return ""
}

func (c *cancelTrace) play(ctx context.Context, turns ...cancelTurn) string {
	for _, turn := range turns {
		for range turn.times {
			if wrong := c.step(ctx, turn.step); wrong != "" {
				return wrong
			}
		}
	}

	return ""
}

// playCancels first stalls a notice in the writer with 15 more queued. Once
// the guest reads again, the callers and the guest take turns from rapid.
func playCancels(t *testing.T, turns []cancelTurn) string {
	t.Helper()

	//nolint:exhaustruct_v5 // The trace starts empty.
	trace := &cancelTrace{guest: commanded(t), reads: make(chan struct{}, 1000)}
	defer close(trace.reads)

	go trace.read()

	ctx := t.Context()
	if wrong := trace.play(ctx, cancelTurn{execute, 15}, cancelTurn{fillWindow, 1},
		cancelTurn{giveUp, 16}); wrong != "" {
		return wrong
	}

	if waiting, slots := trace.control.Notices(); waiting != 15 || slots != 16 {
		return fmt.Sprintf(
			"during a stalled write: %d notices queued, %d slots held",
			waiting,
			slots,
		)
	}

	// A canceled signal and a canceled exec both reach this guest. Only the exec
	// gets a notice.
	if wrong := trace.play(ctx, cancelTurn{readControl, 32}, cancelTurn{signalCall, 1},
		cancelTurn{giveUp, 1}, cancelTurn{readControl, 1}); wrong != "" {
		return wrong
	}

	if wrong := trace.play(ctx, turns...); wrong != "" {
		return wrong
	}

	const most = 20 * 20 // generated steps

	if wrong := trace.play(
		ctx,
		cancelTurn{giveUp, most},
		cancelTurn{readControl, 2 * most},
	); wrong != "" {
		return wrong
	}

	if wrong := compareNotices(trace.messages, trace.sent); wrong != "" {
		return wrong
	}

	if kept := trace.control.Kept(); kept != 0 {
		return fmt.Sprint("the host keeps entries: ", kept)
	}

	return ""
}

func compareNotices(messages [][]byte, sent int) string {
	open, requests := map[string]bool{}, 0

	for _, message := range messages {
		var request guestv1.Request

		err := json.Unmarshal(message, &request)
		if err != nil {
			return fmt.Sprint("reading a request or notice: ", err)
		}

		if request.Id != "" {
			open[request.Id] = request.Method == execute
			requests++

			continue
		}

		var notice guestv1.CancelRequestParams

		err = json.Unmarshal(request.Params, &notice)
		if err != nil || request.Method != "$/cancelRequest" || !open[notice.Id] {
			return fmt.Sprintf("unexpected notice for %q: %v", notice.Id, err)
		}

		delete(open, notice.Id)
	}

	for id, missing := range open {
		if missing {
			return "no notice for " + id
		}
	}

	if requests != sent {
		return fmt.Sprintf("%d requests read for %d sent", requests, sent)
	}

	return ""
}
