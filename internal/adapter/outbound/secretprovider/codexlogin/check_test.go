// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package codexlogin_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Check takes a sign-in whether or not its access token has ended, and reports no end for
// it, so that nothing takes the token's end for the sign-in's.
func TestCheckExpiry(t *testing.T) {
	t.Parallel()

	provider := fakeProvider(t)

	rapid.Check(t, func(run *rapid.T) {
		const month = 30 * 24 * 3600

		// The target draws few cases for TestRefresh, and a check starts no program. So each
		// case here takes many values.
		values := rapid.SliceOfN(rapid.Int64Range(-month, month), 250, 250)

		for _, left := range values.Draw(run, "seconds to expiry") {
			raw := authJSON("check", oldAcct, time.Now().Unix()+left, 0)

			account, err := provider.Check(run.Context(), "", secret.NewBytes([]byte(raw)))
			if err != nil || account.Name != "" || !account.Expires.IsZero() {
				run.Fatalf("Check() = %v, %v with %d seconds left", account, err, left)
			}
		}
	})
}
