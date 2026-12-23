// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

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
			case <-request.Context().Done(): // nobody reads in TestSlowHost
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

func serve(t *testing.T) (peer, <-chan error, func()) {
	t.Helper()

	host := peer{make(chan string), make(chan string, 16)}
	session, far := dial(t, host.ServeHTTP)
	served := make(chan error, 1)

	go func() {
		//nolint:exhaustruct_v5 // the others are unknown
		served <- session.Serve(t.Context(), hostconn.Calls{
			Health: func(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error) {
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
	}()

	return host, served, func() { _ = far.Close() }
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

		host.expect(t, 1, `"code":-32005`) // it hung all along

		host.call(10, "exec", command)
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

// A host that stops reading, but keeps the connection, loses the session.
func TestSlowHost(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session, _ := dial(t, peer{nil, nil}.ServeHTTP)

		// The test would hang here without a deadline on Send.
		for session.Send(make([]byte, shared.MaxMessage)) == nil {
			synctest.Wait()
		}
	})
}
