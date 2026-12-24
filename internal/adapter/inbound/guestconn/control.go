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
	"strings"
	"sync"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// maxGuestText is about how much of the guest's text an error carries.
const maxGuestText = 200

var (
	// ErrViolation is a guest that broke the rules of the control stream or of a
	// command's stream.
	ErrViolation = errors.New("guest broke the rules of the protocol")

	errNotice = errors.New("a notification that nothing waits for")
)

// short cuts text that has some of the guest's in it.
func short(text string) string {
	if len(text) <= maxGuestText {
		return text
	}

	return strings.ToValidUTF8(text[:maxGuestText], "") + "..."
}

// cut is an error whose text is short.
type cut struct{ error }

func (c cut) Error() string { return short(c.error.Error()) }

func (c cut) Unwrap() error { return c.error }

// Control is the control stream of a session. Its Call is safe for concurrent
// use.
type Control struct {
	checker *wirecheck.Checker
	end     func(error) // ends the session
	exited  func(guestv1.ContainerExitedParams)
	execs   *execRegistry

	// outbox has no buffer, so that a message which the writer didn't take never
	// reaches the guest.
	outbox chan []byte
	// cancels has the newest notices that cancel a call. Only sent calls get one,
	// so there's room for each while the guest doesn't read.
	cancels chan []byte
	slots   chan struct{} // a call holds one
	done    chan struct{} // closed once the stream is over

	mu sync.Mutex
	// pending has each call by its id, while its caller waits for the answer.
	pending map[string]*call
	// starts has each container.start whose container hasn't exited.
	starts map[string]bool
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
		checker: s.server.checker, end: s.end, exited: s.server.config.Exited, execs: s.execs,
		pending: map[string]*call{}, starts: map[string]bool{},
		outbox: make(chan []byte), cancels: make(chan []byte, maxCalls),
		slots: make(chan struct{}, maxCalls), done: make(chan struct{}),
	}
	out := http.NewResponseController(writer)

	var working sync.WaitGroup

	// The guest waits for the status before it reads or sends.
	writer.WriteHeader(http.StatusOK)

	if out.Flush() == nil {
		working.Go(func() { control.read(request.Body) })

		// Not one of working, so that the session ends whatever Ready does.
		go s.server.config.Ready(control)

		control.write(writer, out.Flush, s.closed)
	}

	s.end(ErrLost) // unless there's a reason already
	close(control.done)

	_ = request.Body.Close() // unblocks the reader

	working.Wait()
}

// write sends each call's request, and the notices that cancel one, until the
// session ends. It waits for a guest that doesn't read, and a call that waits
// for it leaves at its own time limit.
func (c *Control) write(writer io.Writer, flush func() error, closed <-chan struct{}) {
	for {
		var next []byte

		select {
		case <-closed:
			return
		case next = <-c.outbox:
		case next = <-c.cancels:
		}

		// The end of the session unblocks this.
		if shared.WriteMessage(writer, next) != nil || flush() != nil {
			return
		}
	}
}

// read handles the guest's messages until the stream ends or one of them breaks
// a rule, and then ends the session. A message may take any time to arrive.
func (c *Control) read(body io.Reader) {
	for {
		message, err := shared.ReadMessage(body)

		switch {
		case err == nil:
			err = c.received(message)
		case !errors.Is(err, shared.ErrMalformed):
			c.end(ErrLost)

			return
		}

		if err != nil {
			c.end(fmt.Errorf("%w: %w", ErrViolation, cut{err}))

			return
		}
	}
}

// received checks one message. An answer goes to the call that waits for it. One
// that nobody waits for is dropped, because an honest guest can be late.
// container.exited is all else that the guest may send.
func (c *Control) received(data []byte) error {
	var (
		callID string
		got    answer
		probe  struct {
			Method string         `json:"method"`
			Error  jsontext.Value `json:"error"`
		}
	)

	// A message that doesn't parse fails the check below.
	_ = json.Unmarshal(data, &probe)

	if probe.Method != "" {
		return c.notified(data)
	}

	if probe.Error != nil {
		response, err := wirecheck.Decode[guestv1.ErrorResponse](c.checker, "ErrorResponse", data)
		if err != nil {
			return err
		}

		response.Error.Message = short(response.Error.Message)
		callID, got.err = response.Id, (*GuestError)(&response.Error)
	} else {
		response, err := wirecheck.Decode[guestv1.ResultResponse](c.checker, "ResultResponse", data)
		if err != nil {
			return err
		}

		callID, got.result = response.Id, response.Result
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	waiting, ok := c.pending[callID]
	if !ok {
		return nil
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

// notified hands a container.exited to the caller of Serve, once for each
// container.start.
func (c *Control) notified(data []byte) error {
	notice, err := wirecheck.Decode[guestv1.Notification](c.checker, "Notification", data)
	if err != nil {
		return err
	}

	if notice.Method != "container.exited" {
		return errNotice
	}

	params, err := wirecheck.Decode[guestv1.ContainerExitedParams](
		c.checker, "ContainerExitedParams", notice.Params,
	)
	if err != nil {
		return err
	}

	c.mu.Lock()
	started := c.starts[params.RequestId]
	delete(c.starts, params.RequestId)
	c.mu.Unlock()

	if !started {
		return errNotice
	}

	c.exited(params)

	return nil
}
