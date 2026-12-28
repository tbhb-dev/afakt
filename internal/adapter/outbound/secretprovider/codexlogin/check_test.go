// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package codexlogin_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Check reports when a sign-in ends, and refuses one that has ended, with the field that
// holds the time.
func TestCheckExpiry(t *testing.T) {
	t.Parallel()

	provider := fakeProvider(t)

	rapid.Check(t, func(run *rapid.T) {
		seconds := rapid.Int64Range(1, 3600).Draw(run, "seconds to expiry")
		rapid.SyncTest(run, func(run *rapid.T) {
			now := time.Now()
			want := now.Add(time.Duration(seconds) * time.Second)
			raw := authJSON("check", oldAcct, want.Unix(), 0)

			account, err := provider.Check(run.Context(), "", port.NewSecretValue([]byte(raw)))
			if err != nil || account.Name != "" || !account.Expires.Equal(want) {
				run.Fatal("the provider did not return only the expected expiry")
			}

			raw = authJSON("check", oldAcct, now.Unix(), 0)
			account, err = provider.Check(run.Context(), "", port.NewSecretValue([]byte(raw)))
			failure, ok := errors.AsType[*secret.Error](err)

			const claim = "tokens.access_token.exp "

			if !ok || failure.Code != secret.ValueInvalid ||
				!strings.HasPrefix(failure.Detail, claim) || !account.Expires.IsZero() {
				run.Fatal("the provider did not reject an ended sign-in with a field error")
			}
		})
	})
}
