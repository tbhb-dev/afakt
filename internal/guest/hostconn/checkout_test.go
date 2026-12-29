// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

var errLastLines = errors.New("the last lines")

// checkoutCall is the params of a workspace.checkout that passes, with more
// fields behind them.
func checkoutCall(size int, more string) string {
	return fmt.Sprintf(`{"id":"co","format":"sha1","commit":%q,"size":%d,`+
		`"tunnel":{"id":"out","input_id":"in"}%s}`, strings.Repeat("0a", 20), size, more)
}

// serveCheckout serves workspace.checkout alone, with function behind it.
func serveCheckout(t *testing.T, function func(
	context.Context, guestv1.WorkspaceCheckoutParams,
) (guestv1.WorkspaceCheckoutResult, error),
) peer {
	t.Helper()

	var calls hostconn.Calls

	calls.WorkspaceCheckout = function
	host, _, _ := serveCalls(t, calls)

	return host
}

func TestCheckoutCallLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ran := 0
		host := serveCheckout(t, func(
			context.Context, guestv1.WorkspaceCheckoutParams,
		) (guestv1.WorkspaceCheckoutResult, error) {
			ran++

			return guestv1.WorkspaceCheckoutResult{Commit: "done"}, nil
		})

		for number, refused := range []string{
			checkoutCall(0, ""), checkoutCall(536870913, ""), checkoutCall(1, `,"folder":"/x"`),
			strings.Replace(checkoutCall(1, ""), "sha1", "sha256", 1),
		} {
			host.call(number, "workspace.checkout", refused)
			host.expect(t, number, `"reason":"invalid_params"`)
		}

		host.call(7, "workspace.checkout", checkoutCall(1, `,"_meta":{"timeout_ms":3600001}`))
		host.expect(t, 7, `"reason":"timeout_too_long"`)

		if ran != 0 {
			t.Error("a refused checkout ran", ran)
		}

		host.call(
			8,
			"workspace.checkout",
			checkoutCall(536870912, `,"_meta":{"timeout_ms":3600000}`),
		)
		host.expect(t, 8, `"result":{"commit":"done"}`)
	})
}

// The answer of a checkout that ran out of time or was canceled waits for its
// function, and has that one's error.
func TestCheckoutCallSettles(t *testing.T) {
	t.Parallel()

	const cleanup = time.Minute

	for name, test := range map[string]struct {
		cancel bool
		after  time.Duration
	}{
		"default time": {false, 5*time.Minute + cleanup},
		"canceled":     {true, cleanup},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				host := serveCheckout(t, func(
					ctx context.Context, _ guestv1.WorkspaceCheckoutParams,
				) (guestv1.WorkspaceCheckoutResult, error) {
					<-ctx.Done()
					time.Sleep(cleanup)

					return guestv1.WorkspaceCheckoutResult{Commit: ""}, &hostconn.CallError{
						Code:   guestv1.ErrorCodeFailedPrecondition,
						Reason: "its_own",
						Err:    errLastLines,
					}
				})
				began := time.Now()

				host.call(1, "workspace.checkout", checkoutCall(1, ""))

				if test.cancel {
					synctest.Wait()

					host.calls <- `{"jsonrpc":"2.0","method":"$/cancelRequest",` +
						`"params":{"id":"c_00000000000000000000000001"}}`
				}

				host.expect(t, 1, `"data":{"reason":"its_own"},"message":"the last lines"`)

				if took := time.Since(began); took != test.after {
					t.Error("answered after", took)
				}
			})
		})
	}
}

// A lost session ends the wait for a checkout that doesn't return.
func TestCheckoutCallLostSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})

		var calls hostconn.Calls

		calls.WorkspaceCheckout = func(
			context.Context, guestv1.WorkspaceCheckoutParams,
		) (guestv1.WorkspaceCheckoutResult, error) {
			<-release

			return guestv1.WorkspaceCheckoutResult{Commit: ""}, nil
		}
		host, served, lose := serveCalls(t, calls)

		host.call(1, "workspace.checkout", checkoutCall(1, ""))
		synctest.Wait()
		lose()

		if <-served == nil {
			t.Error("served a lost session without an error")
		}

		close(release)
	})
}
