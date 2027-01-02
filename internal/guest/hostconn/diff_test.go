// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// A diff that ran out of time or was canceled is answered once its function has
// cleaned up, and the answer says which of the two it was.
func TestDiffCallSettles(t *testing.T) {
	t.Parallel()

	const cleanup = 5 * time.Second

	params := `{"tunnel":{"id":"t"},"from":"` + strings.Repeat("0a", 20) + `"}`

	for name, test := range map[string]struct {
		cancel bool
		after  time.Duration
		reason string
	}{
		"default time": {false, 10*time.Minute + cleanup, `"reason":"deadline_exceeded"`},
		"by the host":  {true, cleanup, `"reason":"canceled"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var (
					calls  hostconn.Calls
					result guestv1.WorkspaceDiffResult
				)

				calls.WorkspaceDiff = func(
					ctx context.Context, _ guestv1.WorkspaceDiffParams,
				) (guestv1.WorkspaceDiffResult, error) {
					<-ctx.Done()
					time.Sleep(cleanup)

					return result, errLastLines
				}
				host, _, _ := serveCalls(t, calls)
				began := time.Now()

				host.call(1, "workspaceDiff", params)

				if test.cancel {
					synctest.Wait()

					host.calls <- `{"jsonrpc":"2.0","method":"$/cancelRequest",` +
						`"params":{"id":"c_00000000000000000000000001"}}`
				}

				host.expect(t, 1, test.reason)

				if took := time.Since(began); took != test.after {
					t.Error("answered after", took)
				}
			})
		})
	}
}
