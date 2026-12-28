// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package codexlogin_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// Check takes a sign-in whether or not its access token has ended, and reports no end for
// it, so that nothing takes the token's end for the sign-in's.
func TestCheckExpiry(t *testing.T) {
	t.Parallel()

	provider := fakeProvider(t)

	rapid.Check(t, func(run *rapid.T) {
		const month = 30 * 24 * 3600

		left := rapid.Int64Range(-month, month).Draw(run, "seconds to expiry")
		raw := authJSON("check", oldAcct, time.Now().Unix()+left, 0)

		account, err := provider.Check(run.Context(), "", port.NewSecretValue([]byte(raw)))
		if err != nil || account.Name != "" || !account.Expires.IsZero() {
			run.Fatalf("Check() = %v, %v with %d seconds left", account, err, left)
		}
	})
}
