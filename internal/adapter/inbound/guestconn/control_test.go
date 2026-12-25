// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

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

// receive returns the id of the next request, which can follow notices.
func (g *guest) receive(t *testing.T) string {
	t.Helper()

	var request guestv1.Request

	for request.Id == "" {
		message, err := shared.ReadMessage(g.from)
		if err != nil || json.Unmarshal(message, &request) != nil {
			t.Fatalf("request %s: %v", message, err)
		}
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
			t.Fatal("a first late answer ended the session")
		}

		machine.send(t, late, healthy)

		err = machine.reason()
		if !errors.Is(err, guestconn.ErrViolation) || !guestconn.IsViolation(err) {
			t.Errorf("a second late answer: %v", err)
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

// checkCallTimeout runs one syncClock or health call and asserts that it either
// answers just before want or times out at want, without $/cancelRequest.
func checkCallTimeout(
	t *testing.T, run *rapid.T, method string, meta *guestv1.Meta,
	caller, want time.Duration, answer bool,
) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)

		ctx, cancel := context.WithTimeout(t.Context(), caller)
		defer cancel()

		var params any = guestv1.HealthParams{UnderscoreMeta: meta}

		reply := healthy

		if method == "syncClock" {
			params = guestv1.SyncClockParams{UnderscoreMeta: meta, Now: "2026-01-02T03:04:05Z"}
			reply = `{"jsonrpc":"2.0","id":"ID","result":{}}`
		}

		began := time.Now()
		done := machine.call(ctx, method, params)
		callID := machine.receive(t)

		if answer {
			time.Sleep(want - time.Millisecond)
			machine.send(t, callID, reply)

			err := <-done
			if err != nil {
				run.Fatalf("%s answered before %v: %v", method, want, err)
			}

			return
		}

		err := <-done
		if !errors.Is(err, guestconn.ErrNoAnswer) || time.Since(began) != want {
			run.Fatalf("%s after %v (want %v): %v", method, time.Since(began), want, err)
		}

		// Only exec sends a cancel notice, so the guest reads the next request.
		machine.health(t, nil)

		next, err := shared.ReadMessage(machine.from)
		if err != nil || !strings.Contains(string(next), `"method":"health"`) {
			run.Fatalf("after the timeout of %s: %s: %v", method, next, err)
		}
	})
}

func drawClockTimeout(run *rapid.T) (*guestv1.Meta, time.Duration) {
	want := 2 * time.Second

	switch rapid.IntRange(0, 5).Draw(run, "kind") {
	case 0: // nil _meta
		return nil, want
	case 1: // empty _meta
		return new(guestv1.Meta), want
	case 2: // zero
		return &guestv1.Meta{TimeoutMs: new(0)}, want //nolint:exhaustruct_v5 // only timeout_ms
	case 3: // negative (invalid)
		neg := rapid.IntRange(-5000, -1).Draw(run, "neg")

		return &guestv1.Meta{TimeoutMs: new(neg)}, want //nolint:exhaustruct_v5 // only timeout_ms
	case 4: // above ceiling (invalid)
		over := rapid.IntRange(5001, 20000).Draw(run, "over")

		return &guestv1.Meta{TimeoutMs: new(over)}, want //nolint:exhaustruct_v5 // only timeout_ms
	default: // valid positive within ceiling
		ms := rapid.IntRange(1, 5000).Draw(run, "ms")
		want = time.Duration(ms)*time.Millisecond + time.Second

		return &guestv1.Meta{TimeoutMs: new(ms)}, want //nolint:exhaustruct_v5 // only timeout_ms
	}
}

// TestCallTimeout checks that syncClock honors valid _meta.timeout_ms values
// up to the five-second ceiling, while health ignores _meta.timeout_ms and an
// earlier caller deadline still wins.
func TestCallTimeout(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		meta, want := drawClockTimeout(run)

		caller := time.Minute

		if rapid.Bool().Draw(run, "shortCaller") {
			ms := rapid.IntRange(10, int(want.Milliseconds())-1).Draw(run, "caller")
			caller = time.Duration(ms) * time.Millisecond
			want = caller
		}

		checkCallTimeout(
			t, run, "syncClock", meta, caller, want, rapid.Bool().Draw(run, "answer"),
		)
	})

	// Health ignores _meta.timeout_ms and keeps its 2-second host limit.
	//nolint:exhaustruct_v5 // only timeout_ms
	checkCallTimeout(
		t, nil, "health", &guestv1.Meta{TimeoutMs: new(5000)}, time.Minute, 2*time.Second, false,
	)
}

// The grace period of a shutdown comes on top of its time limit.
func TestShutdownGrace(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		began, grace := time.Now(), 5000
		done := machine.call(t.Context(), "shutdown",
			guestv1.ShutdownParams{UnderscoreMeta: nil, GraceMs: &grace})
		machine.receive(t)

		err := <-done
		if !errors.Is(err, guestconn.ErrNoAnswer) || time.Since(began) != 16*time.Second {
			t.Errorf("shutdown after %v: %v", time.Since(began), err)
		}
	})
}

// An answer that crosses the cancel of its call counts for it or is dropped.
func TestCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		ctx, cancel := context.WithCancel(t.Context())
		done := machine.call(ctx, "exec", struct{}{})
		callID := machine.receive(t)

		go cancel()

		machine.send(t, callID, executed)

		err := <-done
		if (err != nil && !errors.Is(err, context.Canceled)) || machine.reason() != nil {
			t.Errorf("crossed: %v", err)
		}

		if err != nil {
			machine.canceled(t, callID)
		}
	})
}

// unanswered expects that each of these calls has ended without an answer.
func unanswered(t *testing.T, calls []chan error) {
	t.Helper()

	for number, done := range calls {
		if len(done) == 0 {
			t.Fatal("a call still waits:", number)
		}

		err := <-done
		if !errors.Is(err, guestconn.ErrNoAnswer) {
			t.Errorf("call %d: %v", number, err)
		}
	}
}

// A guest that's silent for 200 calls and then answers them all keeps its
// session. Meanwhile, each call has ended, and the host keeps nothing of it.
func TestLateAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		health := func() chan error { return machine.call(t.Context(), "health", struct{}{}) }

		calls := make([]chan error, 0, 200)

		for range 199 { // each waits for 2 seconds, so more than ten run at once
			calls = append(calls, health())

			time.Sleep(150 * time.Millisecond)
		}

		// This request and the health checks fit in the window without a reader.
		limited, cancel := context.WithTimeout(t.Context(), 11*time.Second)
		defer cancel()

		calls = append(calls, machine.call(limited, "exec", []string{strings.Repeat("a", 40<<10)}))

		time.Sleep(11 * time.Second)
		synctest.Wait()

		unanswered(t, calls)

		for range 200 {
			machine.send(t, machine.receive(t), healthy)
		}

		synctest.Wait()

		if kept, left := machine.control.Kept(), machine.control.Abandoned(); kept != 0 ||
			left != 0 {
			t.Errorf("kept %d, abandoned %d", kept, left)
		}

		next := health()

		machine.send(t, machine.receive(t), healthy)

		err := errors.Join(<-next, machine.reason())
		if err != nil {
			t.Error(err)
		}
	})
}

const exited = `{"jsonrpc":"2.0","method":"container.exited","params":` +
	`{"name":"a","request_id":"ID","reason":"exited","code":3,"finished_at_ms":1}}`

func TestContainerExited(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		machine.call(t.Context(), "container.start", started)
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

// started is a container.start of the container in exited, which is held.
//
//nolint:exhaustruct_v5,gochecknoglobals // nothing changes it
var started = guestv1.ContainerStartParams{Name: "a"}

// Each of these ends the session, with little of the guest's text in the reason.
func TestBadMessages(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 4000)

	for name, message := range map[string]string{
		"an exit without a start":   strings.ReplaceAll(exited, "ID", "c_00000000000000000000000000"),
		"an exit with another name": strings.Replace(exited, `"a"`, `"b"`, 1),
		"a lost container's code":   strings.Replace(exited, `"exited","code"`, `"lost","code"`, 1),
		"an unknown notification":   `{"jsonrpc":"2.0","method":"taskExited","params":{}}`,
		"a request":                 `{"jsonrpc":"2.0","id":"ID","method":"health","params":{}}`,
		"a long field":              `{"jsonrpc":"2.0","id":"ID","result":{},"` + long + `":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine := commanded(t)
				machine.call(t.Context(), "container.start", started)
				machine.send(t, machine.receive(t), message)

				err := machine.reason()
				if !errors.Is(err, guestconn.ErrViolation) || len(err.Error()) > 400 {
					t.Errorf("reason: %v", err)
				}

				// What the message check has quoted is still whole.
				_, quoted, found := strings.Cut(err.Error(), `"`)
				_, broken := strconv.Unquote(`"` + quoted)

				if found && broken != nil {
					t.Errorf("a cut quote: %v", err)
				}
			})
		})
	}
}

// A guest may pause in the middle of a message, however long.
func TestStalledMessage(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		never := machine.health(t, nil)
		late := machine.receive(t)
		machine.waitErr(t, never, guestconn.ErrNoAnswer)

		// A 78-byte late answer to a real abandoned call.
		message := "\x00\x00\x00N" + strings.ReplaceAll(healthy, "ID", late)
		_, begun := io.WriteString(machine.sender, message[:5])

		time.Sleep(time.Hour)

		_, err := io.WriteString(machine.sender, message[5:])
		done := machine.health(t, new(guestv1.HealthResult))
		machine.send(t, machine.receive(t), healthy)

		err = errors.Join(begun, err, <-done, machine.reason())
		if err != nil {
			t.Error(err)
		}
	})
}

// While a guest doesn't read, each call leaves at its own time limit. The guest
// keeps its session, and gets the message that waited.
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
		limited, cancel := context.WithTimeout(t.Context(), 11*time.Second)
		defer cancel()

		first := machine.call(limited, "exec", params)
		second := machine.call(limited, "exec", params)

		synctest.Wait()

		err := <-machine.health(t, nil)
		if !errors.Is(err, guestconn.ErrNotSent) || time.Since(began) != 2*time.Second {
			t.Errorf("health after %v: %v", time.Since(began), err)
		}

		err = errors.Join(<-first, <-second)
		if !errors.Is(err, guestconn.ErrNoAnswer) || time.Since(began) != 11*time.Second {
			t.Errorf("exec after %v: %v", time.Since(began), err)
		}

		time.Sleep(time.Hour)
		machine.receive(t)
		machine.receive(t)

		if machine.reason() != nil {
			t.Error("the session ended")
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

const accepted = `{"jsonrpc":"2.0","id":"ID","result":{"started":true}}`

const refused = `{"jsonrpc":"2.0","id":"ID","error":{"code":-32003,` +
	`"message":"a","data":{"reason":"not_ready"}}}`

// A call of exec waits for a paused guest, as long as its caller and the session
// last. The host keeps nothing of a session that has ended.
func TestCallWaits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		ctx, cancel := context.WithCancel(t.Context())
		answered := machine.call(t.Context(), "exec", struct{}{})
		callID := machine.receive(t)
		canceled := machine.call(ctx, "exec", struct{}{})

		machine.receive(t)

		lost := machine.call(t.Context(), "container.start", started)

		machine.receive(t)
		time.Sleep(10 * time.Minute)
		machine.send(t, callID, executed)

		cancel()

		got, err := <-answered, <-canceled
		why := errors.Is(err, context.Canceled)

		if got != nil || !why || !errors.Is(err, guestconn.ErrNoAnswer) {
			t.Error("answered, and canceled:", got, err)
		}

		_ = machine.client.Close()

		err = <-lost
		if !errors.Is(err, guestconn.ErrNoAnswer) || !errors.Is(err, guestconn.ErrSessionEnded) {
			t.Error("lost:", err)
		}

		<-machine.control.Done()

		err = <-machine.call(t.Context(), "container.start", started)

		kept, left := machine.control.Kept(), machine.control.Abandoned()
		if kept != 0 || left != 0 || !errors.Is(err, guestconn.ErrNotSent) {
			t.Errorf("after the end: %v, kept: %d, abandoned: %d", err, kept, left)
		}
	})
}

// Sixteen waiting commands hold up neither health nor shutdown.
func TestBesideCommands(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		for range 16 {
			machine.call(t.Context(), "exec", struct{}{})
			machine.receive(t)
		}

		machine.health(t, nil)
		machine.receive(t)
		machine.call(t.Context(), "shutdown", struct{}{})
		machine.receive(t)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := <-machine.call(ctx, "exec", struct{}{})
		if !errors.Is(err, guestconn.ErrNotSent) {
			t.Error("the seventeenth command:", err)
		}
	})
}

// Only the end of its own session closes Done.
func TestDone(t *testing.T) {
	t.Parallel()

	for message, want := range map[string]error{"": guestconn.ErrLost, "[]": guestconn.ErrViolation} {
		synctest.Test(t, func(t *testing.T) {
			machine := commanded(t)
			_ = machine.dial().Close() // a stray connection

			stray := <-machine.ended

			synctest.Wait()

			select {
			case <-machine.control.Done():
				t.Fatal("a stray connection closed Done:", stray)
			default:
			}

			if message == "" {
				_ = machine.client.Close()
			} else {
				machine.send(t, "", message)
			}

			<-machine.control.Done()

			if !errors.Is(machine.control.Err(), want) {
				t.Error("ended:", machine.control.Err())
			}
		})
	}
}

// An exit report that arrived before the connection closed reaches Exited before
// Done closes, also while the reader is behind.
func TestExitBeforeDone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)
		machine.exited = make(chan guestv1.ContainerExitedParams) // the reader waits in Exited

		var ids [2]string

		for i := range ids {
			machine.call(t.Context(), "container.start", started)
			ids[i] = machine.receive(t)
		}

		for _, callID := range ids {
			machine.send(t, callID, exited)
		}

		synctest.Wait() // both reports have arrived

		// The host closes the connection. synctest.Wait can't follow that: the
		// end of a session waits for its streams with a mutex.
		if send(t, machine.client, http.MethodGet, "http://host/nothing", http.NoBody) != 0 {
			t.Fatal("the session is open")
		}

		for _, callID := range ids {
			select {
			case <-machine.control.Done():
				t.Error("Done closed before Exited")
			default:
			}

			if (<-machine.exited).RequestId != callID {
				t.Error("exited out of order")
			}
		}

		<-machine.control.Done()
	})
}

const (
	healthy      = `{"jsonrpc":"2.0","id":"ID","result":{"uptime_ms":2}}`
	clockOK      = `{"jsonrpc":"2.0","id":"ID","result":{}}`
	methodHealth = "health"
	methodClock  = "syncClock"
	actAbandon   = "abandon"
	actReply     = "reply"
)

func violationProblem(peer *guest, msg string) string {
	err := peer.reason()
	if !errors.Is(err, guestconn.ErrViolation) || !guestconn.IsViolation(err) {
		return fmt.Sprintf("%s: reason = %v, want ErrViolation", msg, err)
	}

	return ""
}

func (g *guest) waitErr(t *testing.T, done chan error, want error) {
	t.Helper()

	if err := <-done; !errors.Is(err, want) { //nolint:noinlineerr // test assertion
		t.Fatalf("got %v, want %v", err, want)
	}
}

func (g *guest) abandonHealth(t *testing.T) string {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := g.call(ctx, methodHealth, guestv1.HealthParams{UnderscoreMeta: nil})
	callID := g.receive(t)

	cancel()
	g.waitErr(t, done, guestconn.ErrNoAnswer)

	return callID
}

// TestLongPauseHealthChecks keeps a session across an hour of 5-second health
// checks sent while the guest holds off reading, then answers them in a burst.
//
//nolint:cyclop,gocognit // linear test script inside synctest.Test
func TestLongPauseHealthChecks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		machine.window = 208 << 10
		sender, from := machine.command(t)
		peer := &guest{machine, <-machine.control, sender, from}

		const total = 720

		var sent, unsent int

		calls := make([]chan error, total)

		for idx := range total {
			calls[idx] = peer.health(t, nil)

			time.Sleep(5 * time.Second)
		}

		synctest.Wait()

		for _, done := range calls {
			switch err := <-done; {
			case errors.Is(err, guestconn.ErrNoAnswer):
				sent++
			case errors.Is(err, guestconn.ErrNotSent):
				unsent++
			}
		}

		if sent != total || unsent != 0 || peer.control.Abandoned() != total {
			t.Fatalf("sent=%d unsent=%d abandoned=%d", sent, unsent, peer.control.Abandoned())
		}

		for range total {
			peer.send(t, peer.receive(t), healthy)
		}

		synctest.Wait()

		if peer.reason() != nil || peer.control.Kept() != 0 || peer.control.Abandoned() != 0 {
			t.Fatalf("kept=%d abandoned=%d", peer.control.Kept(), peer.control.Abandoned())
		}

		next := peer.health(t, new(guestv1.HealthResult))
		peer.send(t, peer.receive(t), healthy)

		if err := errors.Join(<-next, peer.reason()); err != nil { //nolint:noinlineerr // test
			t.Error(err)
		}
	})
}

func playUnknown(t *testing.T, peer *guest, kind string) {
	t.Helper()

	switch kind {
	case "unknown ULID":
		peer.send(t, "c_00000000000000000000000000", healthy)
	case "forgotten ID":
		for range 2 {
			peer.call(t.Context(), execute, []string{strings.Repeat("a", 40<<10)})
		}

		synctest.Wait()

		before := peer.control.PendingIDs()
		ctx, cancel := context.WithCancel(t.Context())
		done := peer.call(ctx, methodHealth, struct{}{})

		synctest.Wait()

		extra := slices.DeleteFunc(peer.control.PendingIDs(), func(id string) bool {
			return slices.Contains(before, id)
		})

		cancel()
		peer.waitErr(t, done, guestconn.ErrNotSent)
		peer.send(t, extra[0], healthy)
	case "second on-time":
		done := peer.health(t, new(guestv1.HealthResult))
		callID := peer.receive(t)
		peer.send(t, callID, healthy)
		peer.waitErr(t, done, nil)
		peer.send(t, callID, healthy)
	case "second late":
		callID := peer.abandonHealth(t)
		peer.send(t, callID, healthy)

		if peer.reason() != nil {
			t.Fatal("first late answer ended session")
		}

		peer.send(t, callID, healthy)
	}
}

func TestUnknownAnswersEndSession(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"unknown ULID", "forgotten ID", "second on-time", "second late"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				peer := commanded(t)
				playUnknown(t, peer, kind)

				if problem := violationProblem(peer, kind); problem != "" {
					t.Error(problem)
				}
			})
		})
	}
}

//nolint:cyclop,gocognit // linear test loop inside synctest.Test
func checkEviction(t *testing.T, limit, steps, pick int) string {
	t.Helper()

	var wrong string

	synctest.Test(t, func(t *testing.T) {
		peer := commanded(t)
		interleave := limit < 4096

		if interleave {
			peer.control.SetAbandonedLimit(limit)
		}

		var retained, evicted []string

		for step := range steps {
			retained = append(retained, peer.abandonHealth(t))
			if len(retained) > limit {
				evicted, retained = append(evicted, retained[0]), retained[1:]
			}

			if got := peer.control.Abandoned(); got != len(retained) || got > limit {
				wrong = fmt.Sprintf("step %d: abandoned=%d want=%d", step, got, len(retained))

				return
			}

			if interleave && step%3 == 0 && len(retained) > 1 {
				idx := (pick + step) % len(retained)
				peer.send(t, retained[idx], healthy)
				retained = slices.Delete(retained, idx, idx+1)

				synctest.Wait()
			}
		}

		for _, callID := range retained {
			peer.send(t, callID, healthy)
		}

		synctest.Wait()

		if peer.reason() != nil || peer.control.Abandoned() != 0 {
			wrong = fmt.Sprintf("after retained: abandoned=%d", peer.control.Abandoned())

			return
		}

		if len(evicted) > 0 {
			peer.send(t, evicted[pick%len(evicted)], healthy)
			wrong = violationProblem(peer, "evicted")
		}
	})

	return wrong
}

// TestAbandonedLimit checks the 4,096-entry bound and FIFO eviction order.
func TestAbandonedLimit(t *testing.T) {
	t.Parallel()

	t.Run("4097", func(t *testing.T) {
		t.Parallel()

		if wrong := checkEviction(t, 4096, 4097, 0); wrong != "" {
			t.Error(wrong)
		}
	})

	t.Run("eviction order", func(t *testing.T) {
		t.Parallel()

		rapid.Check(t, func(run *rapid.T) {
			limit := rapid.IntRange(2, 8).Draw(run, "limit")
			steps := rapid.IntRange(limit+1, limit+10).Draw(run, "steps")
			pick := rapid.IntRange(0, 1000).Draw(run, "pick")

			if wrong := checkEviction(t, limit, steps, pick); wrong != "" {
				run.Fatal(wrong)
			}
		})
	})
}

type modelCall struct {
	id, method string
	done       chan error
	cancel     context.CancelFunc
}

type lateModel struct {
	t      *testing.T
	peer   *guest
	paused bool
	unread int

	pending                       []modelCall
	abandoned, answered, lateDone []string
}

func (m *lateModel) step(action string, pick int) {
	switch action {
	case "call":
		m.sendCall(pick)
	case "pause":
		m.paused = true
	case "resume":
		m.paused = false

		for range m.unread {
			m.abandoned = append(m.abandoned, m.peer.receive(m.t))
		}

		m.unread = 0
	case actAbandon, actReply:
		m.finishPending(pick, action == actAbandon)
	case "late":
		if len(m.abandoned) > 0 {
			idx := pick % len(m.abandoned)
			m.peer.send(m.t, m.abandoned[idx], healthy)
			m.lateDone = append(m.lateDone, m.abandoned[idx])
			m.abandoned = slices.Delete(m.abandoned, idx, idx+1)
		}
	}
}

func (m *lateModel) sendCall(pick int) {
	method := [3]string{methodHealth, execute, methodClock}[pick%3]
	params := any(guestv1.HealthParams{UnderscoreMeta: nil})

	switch method {
	case execute:
		params = struct{}{}
	case methodClock:
		//nolint:exhaustruct_v5 // no _meta
		params = guestv1.SyncClockParams{Now: "2026-01-02T03:04:05Z"}
	}

	ctx, cancel := context.WithCancel(m.t.Context())
	m.t.Cleanup(cancel)

	done := m.peer.call(ctx, method, params)

	synctest.Wait()

	if m.paused {
		cancel()
		synctest.Wait()

		if errors.Is(<-done, guestconn.ErrNoAnswer) {
			m.unread++
		}

		return
	}

	select {
	case err := <-done:
		if !errors.Is(err, guestconn.ErrNotSent) {
			m.t.Errorf("call: %v", err)
		}
	default:
		m.pending = append(m.pending, modelCall{m.peer.receive(m.t), method, done, cancel})
	}
}

func (m *lateModel) finishPending(pick int, abandon bool) {
	if len(m.pending) == 0 {
		return
	}

	idx := pick % len(m.pending)
	item := m.pending[idx]
	m.pending = slices.Delete(m.pending, idx, idx+1)

	if abandon {
		item.cancel()
		synctest.Wait()
		m.peer.waitErr(m.t, item.done, guestconn.ErrNoAnswer)
		m.abandoned = append(m.abandoned, item.id)

		return
	}

	reply := map[string]string{execute: executed, methodClock: clockOK, methodHealth: healthy}
	m.peer.send(m.t, item.id, reply[item.method])
	m.peer.waitErr(m.t, item.done, nil)
	m.answered = append(m.answered, item.id)
}

func (m *lateModel) finish(fault string, pick int) string {
	m.step("resume", 0)
	synctest.Wait()

	if m.peer.reason() != nil || m.peer.control.Abandoned() != len(m.abandoned) {
		return fmt.Sprintf("prefix: reason=%v abandoned=%d want=%d",
			m.peer.reason(), m.peer.control.Abandoned(), len(m.abandoned))
	}

	for len(m.pending) > 0 {
		m.finishPending(0, false)
	}

	for len(m.abandoned) > 0 {
		m.step("late", 0)
	}

	synctest.Wait()

	if m.peer.reason() != nil || m.peer.control.Abandoned() != 0 {
		return fmt.Sprintf("after drain: abandoned=%d", m.peer.control.Abandoned())
	}

	choices := map[string][]string{
		"unknown": {"c_00000000000000000000000000"}, "dup-ontime": m.answered, "dup-late": m.lateDone,
	}[fault]
	if len(choices) > 0 {
		m.peer.send(m.t, choices[pick%len(choices)], healthy)

		return violationProblem(m.peer, fault)
	}

	return ""
}

// TestLateAndUnknownAnswers checks call, pause, reply, and fault sequences.
func TestLateAndUnknownAnswers(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		ops := rapid.SliceOfN(rapid.SampledFrom(
			[]string{"call", "pause", "resume", actAbandon, actReply, "late"},
		), 4, 24).Draw(run, "ops")
		fault := rapid.SampledFrom([]string{"none", "unknown", "dup-ontime", "dup-late"}).
			Draw(run, "fault")
		pick := rapid.IntRange(0, 1000).Draw(run, "pick")

		var wrong string

		synctest.Test(t, func(t *testing.T) {
			model := &lateModel{t: t, peer: commanded(t)} //nolint:exhaustruct_v5 // starts empty
			for idx, op := range ops {
				model.step(op, pick+idx)
			}

			wrong = model.finish(fault, pick)
		})

		if wrong != "" {
			run.Fatal(wrong)
		}
	})
}

// runCommand runs one command to its end, or loses it in one of three ways.
func (g *guest) runCommand(t *testing.T, turn int) {
	t.Helper()

	exec, done := g.exec(t)
	callID := g.receive(t)

	if turn%4 == 0 {
		g.send(t, callID, refused)
	} else {
		g.send(t, callID, executed)
	}

	err := <-done
	if (err != nil) != (turn%4 == 0) {
		t.Error("exec:", err)
	}

	switch turn % 4 {
	case 0, 1:
		_ = exec.Close() // before a stream opens
	case 2: // the guest never opens a stream
	case 3:
		body, out := io.Pipe()
		resp := postExec(t, g.client, "/v1/execs/a", exec.Tunnel.Id, body)

		go exit(out)

		_, _, err = drainExec(exec)
		if !errors.Is(err, io.EOF) {
			t.Error(err)
		}

		_ = resp.Body.Close()
	}
}

// Nothing stays of 1,000 starts and 1,000 commands that ended, were refused, or
// were given up.
func TestManyCommands(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := commanded(t)

		for turn := range 1000 {
			time.Sleep(10 * time.Millisecond) // stay within the limit on new streams

			ctx, cancel := context.WithCancel(t.Context())
			machine.call(ctx, "container.start", started)
			callID := machine.receive(t)

			switch turn % 3 {
			case 0:
				machine.send(t, callID, accepted)
				machine.send(t, callID, exited)
				<-machine.exited
			case 1:
				machine.send(t, callID, refused)
				synctest.Wait()
			case 2:
				cancel()
				synctest.Wait()
				machine.send(t, callID, refused) // late
				machine.send(t, callID, exited)  // It may still come.
				<-machine.exited
			}

			cancel()
			machine.runCommand(t, turn)
		}

		time.Sleep(time.Minute) // the limit for the streams that never opened
		synctest.Wait()

		if kept := machine.control.Kept(); kept != 0 || machine.reason() != nil {
			t.Error("kept:", kept)
		}
	})
}
