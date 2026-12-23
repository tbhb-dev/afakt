// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// ErrViolation is a guest that broke the rules of the control stream.
var ErrViolation = errors.New("guest broke the rules of the control stream")

var errUnasked = errors.New("an answer that no call waits for")

// Control is the control stream of a session. Its Call is safe for concurrent
// use.
type Control struct {
	checker *wirecheck.Checker
	end     func(error) // ends the session

	// outbox has no buffer, so that a message which the writer didn't take never
	// reaches the guest.
	outbox chan []byte
	slots  chan struct{} // a call holds one
	done   chan struct{} // closed once the stream is over

	mu sync.Mutex
	// pending has each call by its id until the guest answers, also one that
	// its caller gave up on.
	pending map[string]*call
}

// call is a request that the guest hasn't answered.
type call struct {
	method method
	answer chan answer // takes one answer without blocking
}

type answer struct {
	result []byte
	err    error
}

// control serves the control stream until the session ends. Its own goroutine
// writes, and another one reads.
func (s *session) control(writer http.ResponseWriter, request *http.Request) {
	control := &Control{ //nolint:exhaustruct_v5 // the mutex starts at zero
		checker: s.server.checker, end: s.end, pending: map[string]*call{},
		outbox: make(chan []byte), slots: make(chan struct{}, maxCalls),
		done: make(chan struct{}),
	}
	out := http.NewResponseController(writer)

	var working sync.WaitGroup

	// The guest waits for the status before it reads or sends.
	writer.WriteHeader(http.StatusOK)

	if out.Flush() == nil {
		working.Go(func() { control.read(request.Body) })
		working.Go(func() { s.server.config.Ready(control) })

		control.write(writer, out.Flush, s.closed)
	}

	s.end(ErrLost) // unless there's a reason already
	close(control.done)

	_ = request.Body.Close() // unblocks the reader

	working.Wait()
}

// write sends each call's request until the session ends.
func (c *Control) write(writer io.Writer, flush func() error, closed <-chan struct{}) {
	for {
		select {
		case <-closed:
			return
		case next := <-c.outbox:
			err := shared.WriteMessage(writer, next)
			if err == nil {
				err = flush()
			}

			if err != nil {
				return
			}
		}
	}
}

// read handles the guest's messages until the stream ends or one of them breaks
// a rule, and then ends the session.
func (c *Control) read(body io.Reader) {
	for {
		message, err := shared.ReadMessage(body)

		switch {
		case err == nil:
			err = c.answered(message)
		case !errors.Is(err, shared.ErrMalformed):
			c.end(ErrLost)

			return
		}

		if err != nil {
			c.end(fmt.Errorf("%w: %w", ErrViolation, err))

			return
		}
	}
}

// answered checks one message, and hands it to the call that waits for it. An
// answer is all that the guest may send.
func (c *Control) answered(message []byte) error {
	var (
		callID string
		got    answer
		probe  struct {
			Error jsontext.Value `json:"error"`
		}
	)

	// A message that doesn't parse fails the check below.
	_ = json.Unmarshal(message, &probe)

	if probe.Error != nil {
		response, err := wirecheck.Decode[guestv1.ErrorResponse](
			c.checker,
			"ErrorResponse",
			message,
		)
		if err != nil {
			return err
		}

		callID, got.err = response.Id, (*GuestError)(&response.Error)
	} else {
		response, err := wirecheck.Decode[guestv1.ResultResponse](
			c.checker,
			"ResultResponse",
			message,
		)
		if err != nil {
			return err
		}

		callID, got.result = response.Id, response.Result
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	waiting, ok := c.pending[callID]
	if !ok {
		return errUnasked
	}

	if got.err == nil {
		err := waiting.method.check(c.checker, got.result)
		if err != nil {
			return err
		}
	}

	delete(c.pending, callID)

	waiting.answer <- got

	return nil
}
