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
	sender, from := machine.command(t)

	return &guest{machine, <-machine.control, sender, from}
}

// command opens a session and returns the two ends of its control stream.
func (w *workload) command(t *testing.T) (*io.PipeWriter, io.ReadCloser) {
	t.Helper()

	body, sender := io.Pipe()

	request, _ := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "http://host/v1/control", body,
	)

	w.client = w.session(t, "1")

	response, err := w.client.RoundTrip(request)
	if err != nil || response == nil || response.StatusCode != http.StatusOK {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _, _ = sender.Close(), response.Body.Close() })

	return sender, response.Body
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

		if machine.reason() != nil {
			t.Error("a late answer ended the session")
		}

		machine.send(t, late, healthy)

		if !errors.Is(machine.reason(), guestconn.ErrViolation) {
			t.Error("a second answer didn't end the session")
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

// call makes a call in the background.
func (g *guest) call(ctx context.Context, method string, params any) chan error {
	done := make(chan error, 1)

	go func() { done <- g.control.Call(ctx, method, params, nil) }()

	return done
}

// canceled expects the notice that cancels the call with this id.
func (g *guest) canceled(t *testing.T, id string) {
	t.Helper()

	want := `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":"` + id + `"}}`

	message, err := shared.ReadMessage(g.from)
	if err != nil || string(message) != want {
		t.Fatalf("cancel %s: %v", message, err)
	}
}

// The grace period of a shutdown comes on top of its time limit.
func TestShutdownGrace(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		began, grace := time.Now(), 5000
		done := machine.call(t.Context(), "shutdown",
			guestv1.ShutdownParams{UnderscoreMeta: nil, GraceMs: &grace})
		callID := machine.receive(t)

		err := <-done
		if !errors.Is(err, guestconn.ErrNoAnswer) || time.Since(began) != 16*time.Second {
			t.Errorf("shutdown after %v: %v", time.Since(began), err)
		}

		machine.canceled(t, callID)
	})
}

// A caller that gives up cancels its call, and the answer may still come. Only
// the newest of those calls are remembered.
func TestCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		giveUp := func() string {
			ctx, cancel := context.WithCancel(t.Context())
			done := machine.call(ctx, "health", struct{}{})
			callID := machine.receive(t)

			cancel()

			err := <-done
			if !errors.Is(err, context.Canceled) {
				t.Errorf("canceled call: %v", err)
			}

			machine.canceled(t, callID)

			return callID
		}

		// An answer that crosses the cancel counts for the call or is dropped.
		ctx, cancel := context.WithCancel(t.Context())
		done := machine.call(ctx, "health", struct{}{})
		callID := machine.receive(t)

		go cancel()

		machine.send(t, callID, healthy)

		err := <-done
		if (err != nil && !errors.Is(err, context.Canceled)) || machine.reason() != nil {
			t.Errorf("crossed: %v", err)
		}

		if err != nil {
			machine.canceled(t, callID)
		}

		oldest, second := giveUp(), giveUp()
		for range 63 {
			giveUp()
		}

		machine.send(t, second, healthy)

		if machine.reason() != nil {
			t.Error("a late answer ended the session")
		}

		machine.send(t, oldest, healthy)

		if !errors.Is(machine.reason(), guestconn.ErrViolation) {
			t.Error("the oldest call is still remembered")
		}
	})
}

const exited = `{"jsonrpc":"2.0","method":"container.exited","params":` +
	`{"name":"a","request_id":"ID","reason":"exited","code":3,"finished_at_ms":1}}`

func TestContainerExited(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		machine.call(t.Context(), "container.start", struct{}{})
		callID := machine.receive(t)

		// It may come before the answer to its start.
		machine.send(t, callID, exited)

		if got := <-machine.exited; got.RequestId != callID || *got.Code != 3 {
			t.Errorf("exited: %+v", got)
		}

		machine.send(t, callID, exited)

		if !errors.Is(machine.reason(), guestconn.ErrViolation) || len(machine.exited) != 0 {
			t.Error("a second exit didn't end the session")
		}
	})
}

// Each of these ends the session, with little of the guest's text in the reason.
func TestBadMessages(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 4000)

	for name, message := range map[string]string{
		"an exit without a start": exited,
		"an unknown notification": `{"jsonrpc":"2.0","method":"taskExited","params":{}}`,
		"a request":               `{"jsonrpc":"2.0","id":"ID","method":"health","params":{}}`,
		"a long field":            `{"jsonrpc":"2.0","id":"ID","result":{},"` + long + `":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine := commanded(t)
				machine.send(t, "c_00000000000000000000000000", message)

				err := machine.reason()
				if !errors.Is(err, guestconn.ErrViolation) || len(err.Error()) > 300 {
					t.Errorf("reason: %v", err)
				}
			})
		})
	}
}

// A guest that stops in the middle of a message has 2 seconds for the rest.
func TestStalledMessage(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)

		// Between messages, the guest may take any time.
		time.Sleep(time.Minute)

		_, err := machine.sender.Write([]byte{0, 0, 0, 9, '{'})
		if err != nil {
			t.Fatal(err)
		}

		time.Sleep(2*time.Second - time.Nanosecond)

		if machine.reason() != nil {
			t.Fatal("ended early")
		}

		time.Sleep(time.Nanosecond)

		if !errors.Is(machine.reason(), guestconn.ErrSlow) {
			t.Error("the session is open")
		}
	})
}

// A guest that stops reading has a minute for a message that waits.
func TestStoppedReading(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		params := guestv1.ExecParams{ //nolint:exhaustruct_v5 // only its size matters
			Command: guestv1.Command{ //nolint:exhaustruct_v5 // no Env or Dir
				Args: []string{strings.Repeat("a", 40<<10)},
			},
		}
		began := time.Now()
		// The second request doesn't fit into the stream's window.
		first := machine.call(t.Context(), "exec", params)
		second := machine.call(t.Context(), "exec", params)

		time.Sleep(time.Minute - time.Nanosecond)

		if machine.reason() != nil {
			t.Fatal("ended early")
		}

		time.Sleep(time.Nanosecond)

		if !errors.Is(machine.reason(), guestconn.ErrSlow) {
			t.Errorf("open after %v", time.Since(began))
		}

		err := errors.Join(<-first, <-second)
		if err == nil {
			t.Error("a call succeeded")
		}
	})
}

// The session ends although Ready hasn't returned.
func TestStuckReady(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		machine.control <- nil // full, so that Ready blocks

		sender, from := machine.command(t)

		synctest.Wait() // until Ready runs, which a closed stream would prevent

		_, _ = sender.Close(), from.Close()

		synctest.Wait()

		if len(machine.ended) != 1 {
			t.Error("Ended didn't fire")
		}

		<-machine.control
		<-machine.control
	})
}

// Only the end of its own session closes Done. Ended is told of each connection.
func TestDone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		over := func() bool {
			synctest.Wait()

			select {
			case <-machine.control.Done():
				return true
			default:
				return false
			}
		}

		_ = machine.dial().Close()

		if machine.reason() == nil || over() {
			t.Error("a stray connection has no Ended, or ended the session")
		}

		_ = machine.client.Close()

		if !over() || !errors.Is(machine.reason(), guestconn.ErrLost) {
			t.Error("the session isn't over")
		}
	})
}
