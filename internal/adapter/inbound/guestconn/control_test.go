// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// guest is the guest's end of a control stream, and the host's handle on it.
type guest struct {
	*workload

	control *guestconn.Control
	sender  *io.PipeWriter
	from    io.ReadCloser
}

// commanded opens a session and its control stream.
func commanded(t *testing.T) *guest {
	t.Helper()

	machine := start(t)
	body, sender := io.Pipe()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "http://host/v1/control", body,
	)
	if err != nil {
		t.Fatal(err)
	}

	response, err := machine.session(t, "1").RoundTrip(request)
	if err != nil || response == nil || response.StatusCode != http.StatusOK {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _, _ = sender.Close(), response.Body.Close() })

	return &guest{machine, <-machine.control, sender, response.Body}
}

// receive returns the id of the next request.
func (g *guest) receive(t *testing.T) string {
	t.Helper()

	var request guestv1.Request

	message, err := shared.ReadMessage(g.from)
	if err != nil || json.Unmarshal(message, &request) != nil {
		t.Fatalf("request %s: %v", message, err)
	}

	return request.Id
}

// send writes a message, with id in place of ID.
func (g *guest) send(t *testing.T, id, message string) {
	t.Helper()

	err := shared.WriteMessage(g.sender, []byte(strings.ReplaceAll(message, "ID", id)))
	if err != nil {
		t.Fatal(err)
	}
}

// reason is why the session ended, or nil while it's open.
func (g *guest) reason() error {
	synctest.Wait()

	if len(g.ended) == 0 {
		return nil
	}

	return <-g.ended
}

// health makes a call in the background.
func (g *guest) health(t *testing.T, result *guestv1.HealthResult) chan error {
	t.Helper()

	done := make(chan error, 1)

	var params guestv1.HealthParams

	go func() { done <- g.control.Call(t.Context(), "health", params, result) }()

	return done
}

const healthy = `{"jsonrpc":"2.0","id":"ID","result":{"uptime_ms":2}}`

// Answers come out of order, late, never and twice.
func TestAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var result guestv1.HealthResult

		machine := commanded(t)
		first := machine.health(t, nil)
		one := machine.receive(t)
		second := machine.health(t, &result)

		machine.send(t, machine.receive(t), healthy)
		machine.send(t, one, `{"jsonrpc":"2.0","id":"ID","error":{"code":-32003,`+
			`"message":"a","data":{"reason":"not_ready"}}}`)

		var failure *guestconn.GuestError

		err := <-first
		if !errors.As(err, &failure) || failure.Data.Reason != "not_ready" {
			t.Errorf("first: %v", err)
		}

		err = <-second
		if err != nil || result.UptimeMs != 2 {
			t.Error(err)
		}

		began := time.Now()
		never := machine.health(t, nil)
		late := machine.receive(t)

		err = <-never
		if !errors.Is(err, guestconn.ErrNoAnswer) || time.Since(began) != 2*time.Second {
			t.Errorf("never answered: %v", err)
		}

		machine.send(t, late, healthy)

		reason := machine.reason()
		if reason != nil {
			t.Errorf("a late answer: %v", reason)
		}

		machine.send(t, late, healthy)

		reason = machine.reason()
		if !errors.Is(reason, guestconn.ErrViolation) {
			t.Errorf("a second answer: %v", reason)
		}
	})
}

// Sixteen calls run at once. A result that doesn't fit ends the session.
func TestSixteenCallsAndABadResult(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		for range 15 {
			machine.health(t, nil)
			machine.receive(t)
		}

		done := machine.health(t, nil)
		last := machine.receive(t)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := machine.control.Call(ctx, "health", guestv1.HealthParams{UnderscoreMeta: nil}, nil)
		if !errors.Is(err, guestconn.ErrNotSent) {
			t.Errorf("the seventeenth: %v", err)
		}

		machine.send(t, last, `{"jsonrpc":"2.0","id":"ID","result":{"uptime_ms":-1}}`)

		both := errors.Join(<-done, machine.reason())
		if !errors.Is(both, guestconn.ErrSessionEnded) || !errors.Is(both, guestconn.ErrViolation) {
			t.Error(both)
		}
	})
}
