// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// peer is a fake host's end of the control stream.
type peer struct{ calls, answers chan string }

func (p peer) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != controlPath {
		echo(writer, request)

		return
	}

	flush := http.NewResponseController(writer)
	_ = flush.Flush()

	go func() {
		for {
			message, err := shared.ReadMessage(request.Body)
			if err != nil {
				return
			}

			select {
			case p.answers <- string(message):
			case <-request.Context().Done(): // nobody reads anymore
			}
		}
	}()

	for {
		select {
		case message := <-p.calls:
			_ = shared.WriteMessage(writer, []byte(message))
			_ = flush.Flush()
		case <-request.Context().Done():
			return
		}
	}
}

// call sends one request, with the id that ends in the given digit.
func (p peer) call(id int, method, params string) {
	p.calls <- fmt.Sprintf(`{"jsonrpc":"2.0","id":"c_%026d","method":%q,"params":%s}`,
		id, method, params)
}

// expect takes the next answer, which has to be for id and contain want.
func (p peer) expect(t *testing.T, id int, want string) {
	t.Helper()

	got := <-p.answers
	if !strings.Contains(got, fmt.Sprintf(`"id":"c_%026d"`, id)) || !strings.Contains(got, want) {
		t.Errorf("answer %s, want %d with %s", got, id, want)
	}
}

// hang runs until its context ends.
func hang(ctx context.Context, _ guestv1.ExecParams) (guestv1.ExecResult, error) {
	<-ctx.Done()

	return guestv1.ExecResult{}, ctx.Err() //nolint:wrapcheck // as it is
}

func serveCalls(t *testing.T, calls hostconn.Calls) (peer, <-chan error, func()) {
	t.Helper()

	host := peer{make(chan string), make(chan string, 32)}
	session, far := dial(t, host.ServeHTTP)
	served := make(chan error, 1)

	go func() { served <- session.Serve(t.Context(), calls) }()

	return host, served, func() { _ = far.Close() }
}

func serve(t *testing.T) (peer, <-chan error, func()) {
	t.Helper()

	//nolint:exhaustruct_v5 // the others are unknown
	return serveCalls(t, hostconn.Calls{
		Health: func(ctx context.Context, _ guestv1.HealthParams) (guestv1.HealthResult, error) {
			if !strings.HasPrefix(hostconn.RequestID(ctx), "c_") {
				t.Error("the call has no id")
			}

			return guestv1.HealthResult{UptimeMs: 7}, nil //nolint:exhaustruct_v5 // no containerd
		},
		Signal: func(context.Context, guestv1.SignalParams) (guestv1.SignalResult, error) {
			return guestv1.SignalResult{}, &hostconn.CallError{
				Code: guestv1.ErrorCodeNotFound, Reason: "no_such_task", Err: os.ErrNotExist,
			}
		},
		Exec: hang,
		Shutdown: func(ctx context.Context, _ guestv1.ShutdownParams) (guestv1.ShutdownResult, error) {
			time.Sleep(time.Second) // a save

			return guestv1.ShutdownResult{Saved: nil}, ctx.Err()
		},
	})
}

const command = `{"id":"one","command":{"args":["true"]}}`

func TestCalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, served, _ := serve(t)

		host.call(1, "exec", `{"id":"one","command":{"args":["true"]},"_meta":{"timeout_ms":3000}}`)
		host.call(2, "health", `{}`)
		host.expect(t, 2, `"result":{"uptime_ms":7}`)
		host.call(3, "reboot", `{}`)
		host.expect(t, 3, `"code":-32601`)
		host.call(4, "attach", `{}`) // no function
		host.expect(t, 4, `"code":-32601`)
		host.call(5, "health", `{"more":1}`)
		host.expect(t, 5, `"code":-32602`)
		host.call(6, "signal", `{"signal":"TERM"}`) // names nothing
		host.expect(t, 6, `"code":-32602`)
		host.call(7, "signal", `{"signal":"TERM","task_id":"one"}`)
		host.expect(t, 7, `"reason":"no_such_task"`)
		host.call(8, "health", `{"_meta":{"timeout_ms":5001}}`)
		host.expect(t, 8, `"reason":"timeout_too_long"`)
		host.call(9, "shutdown", `{"grace_ms":60001}`)
		host.expect(t, 9, `"reason":"invalid_params"`)
		host.call(13, "shutdown", `{"grace_ms":-1}`)
		host.expect(t, 13, `"reason":"invalid_params"`)

		host.expect(t, 1, `"code":-32005`) // it hung all along

		host.call(10, "exec", command)
		time.Sleep(24 * time.Hour) // without timeout_ms, it has no limit
		host.call(11, "shutdown", `{}`)
		host.call(12, "health", `{}`)
		host.expect(t, 12, `"reason":"shutting_down"`)
		host.expect(t, 11, `"result":{"saved":[]}`)

		err := <-served // with call 10 still open
		if err != nil {
			t.Error(err)
		}
	})
}

func TestLostSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, served, lose := serve(t)

		host.call(1, "exec", command)
		synctest.Wait()
		lose()

		if <-served == nil {
			t.Error("served a lost session without an error")
		}
	})
}

// A host that sends garbage loses the session, but still reads the answers.
func TestCancelledByLoss(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, served, _ := serve(t)

		host.call(1, "exec", command)
		host.call(2, "shutdown", `{}`) // its save keeps the session open

		host.calls <- "x"

		host.expect(t, 1,
			`"code":-32006,"data":{"reason":"session_lost"},"message":"the session was lost"`)
		host.expect(t, 2, `"result"`)

		err := <-served
		if err != nil {
			t.Error(err)
		}
	})
}

// A host that stops reading for an hour keeps the session, and gets each message.
func TestSlowHost(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// More than the 1 MiB that a host takes in without reading.
		host, sent := peer{nil, make(chan string)}, make(chan error, 32)
		session, _ := dial(t, host.ServeHTTP)

		go func() {
			for range cap(sent) {
				sent <- session.Send(make([]byte, shared.MaxMessage))
			}
		}()

		time.Sleep(time.Hour)

		if len(sent) == cap(sent) {
			t.Error("no message had to wait")
		}

		for range cap(sent) {
			<-host.answers

			err := <-sent
			if err != nil {
				t.Error(err)
			}
		}
	})
}

//nolint:paralleltest // It replaces the program's log.
func TestBadFunctions(t *testing.T) {
	const secret = "hunter2" // of a panic

	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	synctest.Test(t, func(t *testing.T) {
		//nolint:exhaustruct_v5 // the others are unknown
		host, _, _ := serveCalls(t, hostconn.Calls{
			Health: func(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error) {
				panic(fmt.Errorf("key %s: %w", secret, os.ErrPermission))
			},
			Signal: func(context.Context, guestv1.SignalParams) (guestv1.SignalResult, error) {
				return guestv1.SignalResult{}, fmt.Errorf("write %s: %w",
					"\xff"+strings.Repeat("é", 4000), syscall.ENOSPC)
			},
			Exec: func(context.Context, guestv1.ExecParams) (guestv1.ExecResult, error) {
				id := strings.Repeat("a", shared.MaxMessage) // too large

				return guestv1.ExecResult{ExecId: id}, nil //nolint:exhaustruct_v5 // not started
			},
		})

		host.call(1, "health", `{}`)
		host.expect(t, 1,
			`"code":-32603,"data":{"reason":"internal"},"message":"the call panicked"}`)

		logged := logs.String()
		if strings.Contains(logged, secret) || !strings.Contains(logged, "type=*fmt.wrapError") ||
			!strings.Contains(logged, "calls_test.go:") {
			t.Errorf("log %s", logged)
		}

		host.call(2, "exec", command)
		host.expect(t, 2, `"reason":"result_too_large"},"message":"the answer is too large"`)
		host.call(3, "signal", `{"signal":"TERM","task_id":"one"}`)

		var got guestv1.ErrorResponse

		err := json.Unmarshal([]byte(<-host.answers), &got) // refuses invalid UTF-8
		text := got.Error.Message

		// The next character doesn't fit into the last byte.
		if err != nil || got.Error.Data.Reason != "internal" || len(text) != 2047 ||
			!utf8.ValidString(text) || !strings.HasPrefix(text, "write \uFFFDéé") {
			t.Errorf("%d bytes, %+v: %v", len(text), got.Error, err)
		}
	})
}

func TestTooManyCalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, _, _ := serve(t)

		for id := range 16 {
			host.call(id+10, "exec", command)
		}

		host.call(10, "exec", command)
		host.expect(t, 10, `"reason":"duplicate_id"`)
		host.call(30, "signal", `{"signal":"TERM","task_id":"one"}`)
		host.expect(t, 30, `"reason":"too_many_calls"`)
		host.call(32, "health", `{}`) // counted on its own
		host.expect(t, 32, `"result":`)
		host.call(31, "shutdown", `{}`) // never one too many
		host.expect(t, 31, `"result":`)
	})
}

// Only a shutdown that worked and was answered lets the caller power off.
func TestFailedShutdown(t *testing.T) {
	t.Parallel()

	for name, lost := range map[string]bool{"failed": false, "unsent": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				//nolint:exhaustruct_v5 // the others are unknown
				host, served, lose := serveCalls(t, hostconn.Calls{
					Shutdown: func(context.Context, guestv1.ShutdownParams) (guestv1.ShutdownResult, error) {
						time.Sleep(time.Second)

						if lost {
							return guestv1.ShutdownResult{Saved: nil}, nil
						}

						return guestv1.ShutdownResult{Saved: nil}, os.ErrPermission
					},
				})

				host.call(1, "shutdown", `{}`)
				synctest.Wait()

				if lost {
					lose()
				}

				if <-served == nil {
					t.Error("served without an error")
				}
			})
		})
	}
}

// Calls of health have a bound of their own, beside the others.
func TestTooManyHealthCalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		//nolint:exhaustruct_v5 // the others are unknown
		host, _, _ := serveCalls(t, hostconn.Calls{
			Exec: hang,
			Health: func(ctx context.Context, _ guestv1.HealthParams) (guestv1.HealthResult, error) {
				<-ctx.Done()

				return guestv1.HealthResult{}, ctx.Err() //nolint:exhaustruct_v5 // none
			},
		})

		for id := range 16 {
			host.call(id+10, "health", `{}`)
		}

		host.call(30, "health", `{}`)
		host.expect(t, 30, `"reason":"too_many_calls"`)
		host.call(31, "exec", `{"id":"one","command":{"args":["true"]},"_meta":{"timeout_ms":1}}`)
		host.expect(t, 31, `"code":-32005`) // admitted
	})
}
