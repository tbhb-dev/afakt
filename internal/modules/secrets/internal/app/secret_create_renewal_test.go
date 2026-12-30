// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// signInEnding is a made-up sign-in of this type whose access token ends at end.
func signInEnding(kind secrets.Type, end time.Time) string {
	if kind == secrets.AgyLogin {
		return fmt.Sprintf(`{"token":{"access_token":"made-up-a","refresh_token":"made-up-r",`+
			`"expiry":%q},"unified":true}`, end.UTC().Format(time.RFC3339))
	}

	claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, end.Unix()))

	return `{"auth_mode":"chatgpt","tokens":{"access_token":"e30.` + claims + `.made-up",` +
		`"account_id":"a","refresh_token":"made-up-r","id_token":"made-up-i"}}`
}

// signedIn has a sign-in with the ID "due" that vendor renews.
func signedIn(
	ctx context.Context, out interface{ Fatal(args ...any) }, kind secrets.Type,
	left time.Duration, vendor provider,
) creatorFix {
	fix, homes := newFixture(), new(fakeHomes)

	var record secrets.Secret

	record.ID, record.Type, record.State, record.Version = "due", kind, secrets.Ready, 1
	fix.database.records[record.ID] = record
	value := signInEnding(kind, time.Now().Add(left))

	_, err := fix.values.Put(ctx, domain.Key("d1", record.ID, 1), item(kind, value))
	if err != nil {
		out.Fatal(err)
	}

	providers := make(map[secrets.Type]app.Provider)
	providers[kind] = vendor

	return creatorFix{fix, homes, nil, app.NewCreator(fix.service, providers, homes, nil)}
}

// A Codex sign-in is renewed only when less than four minutes are left, however long ago
// its access token ended. Any other starts no renewal and logs nothing.
func TestCodexRenewalDue(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		const day = 24 * 3600

		left := time.Duration(rapid.OneOf(
			rapid.Just(int64(240)), rapid.Just(int64(239)), rapid.Just(int64(day)),
			rapid.Int64Range(-14*day, day),
		).Draw(run, "seconds left")) * time.Second

		rapid.SyncTest(run, func(run *rapid.T) {
			calls := 0
			fix := signedIn(run.Context(), run, secrets.CodexLogin, left,
				func(context.Context) error {
					calls++

					return nil
				})
			err := fix.cr.Refresh(run.Context(), "due", 1)
			due := left < 4*time.Minute

			if err != nil || calls == 1 != due || calls > 1 || fix.output.Len() != 0 {
				run.Fatalf("%s left: %d renewals, %v, log %q", left, calls, err, fix.output)
			}
		})
	})
}

// Fifty requests at once with a sign-in that's due cause one renewal, also two weeks after
// its access token ended, and all of them get the new token.
func TestFiftyShareOneRenewal(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32

		fix := signedIn(t.Context(), t, secrets.CodexLogin, -14*24*time.Hour,
			func(context.Context) error {
				calls.Add(1)
				time.Sleep(30 * time.Second)

				return nil
			})

		var group sync.WaitGroup

		for range 50 {
			group.Go(func() {
				err := fix.cr.Refresh(t.Context(), "due", 1)
				grant, grantErr := fix.service.GrantForProfile(t.Context(), "due")

				if err != nil || grantErr != nil || string(grant.Value()) != madeUp {
					t.Errorf("Refresh() = %v, then a grant: %v", err, grantErr)
				}
			})
		}

		group.Wait()

		if calls.Load() != 1 {
			t.Errorf("%d renewals, want one", calls.Load())
		}
	})
}

// A renewal can take five minutes for Codex and 45 seconds for agy, also after the
// request that waited for it has given up. Its temporary home stays until it's over.
func TestRenewalLimit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		kind    secrets.Type
		answer  time.Duration
		version uint64 // Once it's over.
	}{
		{secrets.CodexLogin, 50 * time.Second, 2},
		{secrets.CodexLogin, 5*time.Minute - time.Second, 2},
		{secrets.CodexLogin, 5*time.Minute + time.Second, 1},
		{secrets.AgyLogin, 44 * time.Second, 2},
		{secrets.AgyLogin, 46 * time.Second, 1},
	} {
		synctest.Test(t, func(t *testing.T) {
			fix := signedIn(t.Context(), t, test.kind, 0,
				func(ctx context.Context) error {
					select {
					case <-time.After(test.answer):
						return nil
					case <-ctx.Done():
						return fmt.Errorf("stopped: %w", ctx.Err())
					}
				})

			waiting, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			gaveUp := fix.cr.Refresh(waiting, "due", 1)
			running := fix.homes.active.Load()

			time.Sleep(10 * time.Minute)
			synctest.Wait()

			got, after := fix.database.records["due"].Version, fix.homes.active.Load()
			if gaveUp == nil || got != test.version || running != 1 || after != 0 {
				t.Errorf("%s after %s: version %d, %v", test.kind, test.answer, got, gaveUp)
			}
		})
	}
}

// The log tells a new sign-in that afakt can't use apart from no new one, and has no
// token either way. The temporary home is gone, and the next renewal waits a minute.
func TestRenewalWarning(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		code    secrets.Code
		message string
	}{
		{secrets.SignInUnusable, "msg=new-sign-in-probably-needed secret_id=due "},
		{secrets.ToolFailed, "msg=sign-in-not-renewed secret_id=due "},
	} {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			fix := signedIn(t.Context(), t, secrets.CodexLogin, 0, func(context.Context) error {
				calls++

				return &secrets.Error{Code: test.code, Detail: ""}
			})
			failed := fix.cr.Refresh(t.Context(), "due", 1)

			log := fix.output.String()
			if !hasCode(failed, test.code) || !strings.Contains(log, test.message) ||
				strings.Count(log, "\n") != 1 || strings.Contains(log, "made-up") ||
				fix.homes.active.Load() != 0 {
				t.Errorf("%s: %v, log %q", test.code, failed, log)
			}

			for range 50 {
				time.Sleep(59 * time.Second / 50)

				_ = fix.cr.Refresh(t.Context(), "due", 1)
			}

			early := calls

			time.Sleep(2 * time.Second)

			_ = fix.cr.Refresh(t.Context(), "due", 1)

			if early != 1 || calls != 2 {
				t.Errorf("%s: %d renewals in 59 s, %d after 61 s", test.code, early, calls)
			}
		})
	}
}
