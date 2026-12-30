// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package codexlogin_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/secrets"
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

			account, err := provider.Check(run.Context(), "", secrets.TextData("auth", raw))
			if err != nil || account.Name != "" || !account.Expires.IsZero() {
				run.Fatalf("Check() = %v, %v with %d seconds left", account, err, left)
			}
		}
	})
}

// Complete keeps every byte of the file. Check refuses another kind of sign-in by the name of
// a field, and its error has nothing of the file.
func TestCheckRefuses(t *testing.T) {
	t.Parallel()

	provider := fakeProvider(t)
	whole := " " + authJSON("check", oldAcct, oldUnix, 0) + "\n"

	cleaned, err := provider.Complete(secrets.TextData("auth", whole))
	if err != nil || cleaned.Data.Text("auth") != whole {
		t.Errorf("Complete() changed the file or failed: %v", err)
	}

	wrong := strings.Replace(whole, "chatgpt", marker+"-mode", 1)
	_, err = provider.Check(t.Context(), "", secrets.TextData("auth", wrong))

	failed, ok := errors.AsType[*secrets.Error](err)
	if !ok || failed.Code != secrets.ValueInvalid || !strings.Contains(failed.Detail, "auth_mode") {
		t.Fatalf("another mode: %v", err)
	}

	claims, _, _ := strings.Cut(strings.SplitN(whole, "e30.", 2)[1], ".")
	for _, part := range []string{marker, claims} {
		if strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, failed), part) {
			t.Errorf("the refusal has a part of the file: %v", err)
		}
	}
}
