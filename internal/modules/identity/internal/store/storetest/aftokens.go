// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// newToken writes a token that nobody has used.
func (checked world) newToken(t *testing.T, after time.Duration) identity.AFToken {
	t.Helper()

	id, err := typeid.FromUUID("af_token", uuid.NewV4().String())
	mustOK(t, err)

	var token identity.AFToken

	token.ID, token.CreatedAt = id, noon().Add(after)
	token.ExpiresAt = token.CreatedAt.Add(time.Hour)
	mustOK(t, checked.first.CreateAFToken(t.Context(), token))

	return token
}

// used is the token as a sign-in has used it.
func used(token identity.AFToken, signIn string) identity.AFToken {
	token.UsedAt, token.AFID = noon().Add(time.Minute), signIn
	token.KeySHA256, token.Computer = keyHash, "studio-2.local"

	return token
}

func (checked world) hasTokens(t *testing.T, want ...identity.AFToken) {
	t.Helper()

	got, err := checked.second.ListAFTokens(t.Context())
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ListAFTokens() = %+v, %v, want %+v", got, err, want)
	}
}

// A constraint keeps the used fields of each token all empty or all set.
func (checked world) refusesPartlyUsed(t *testing.T) {
	t.Helper()

	querier, err := checked.handles[0].Querier(t.Context())
	if err != nil || querier == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	for _, one := range []string{
		"used_at=expires_at", "af_sign_in_id='" + signInA + "'", "key_sha256='" + keyHash + "'",
		"computer_name='a'",
	} {
		_, err = querier.ExecContext(t.Context(), "UPDATE af_tokens SET "+one)
		if err == nil || !strings.Contains(err.Error(), "af_tokens_used_check") {
			t.Errorf("only %s: %v", one, err)
		}
	}
}

func checkAFTokens(t *testing.T, checked world) {
	t.Helper()

	ctx, records := t.Context(), checked.first
	checked.hasTokens(t)

	newer := checked.newToken(t, time.Microsecond)
	older := checked.newToken(t, 0)
	checked.hasTokens(t, older, newer)

	checked.refusesPartlyUsed(t)

	for name, spoil := range map[string]func(*identity.AFToken){
		"no time":        func(token *identity.AFToken) { token.UsedAt = time.Time{} },
		"no computer":    func(token *identity.AFToken) { token.Computer = "" },
		"no such name":   func(token *identity.AFToken) { token.Computer = "Studio 2" },
		"a NUL":          func(token *identity.AFToken) { token.Computer = "a\x00b" },
		"a long name":    func(token *identity.AFToken) { token.Computer = strings.Repeat("a", len(keyHash)) },
		"a short hash":   func(token *identity.AFToken) { token.KeySHA256 = "0a" },
		"another form":   func(token *identity.AFToken) { token.AFID = strings.ToUpper(signInA) },
		"no sign-in":     func(token *identity.AFToken) { token.AFID = "" },
		"no token of it": func(token *identity.AFToken) { token.ID = pasted },
	} {
		spoiled := used(newer, signInA)
		spoil(&spoiled)

		if records.UseAFToken(ctx, spoiled) == nil {
			t.Errorf("used with %s", name)
		}
	}

	checked.undone(t, func(ctx context.Context) error {
		return records.UseAFToken(ctx, used(newer, signInA))
	})
	checked.undone(t, func(ctx context.Context) error {
		return records.DeleteAFToken(ctx, newer.ID)
	})
	checked.hasTokens(t, older, newer)

	mustOK(t, records.UseAFToken(ctx, used(older, signInA)))
	wantIs(t, records.UseAFToken(ctx, used(older, signInB)), identity.ErrAFTokenUsed)

	got, err := records.LockAFToken(ctx, older.ID)
	if err != nil || got != used(older, signInA) {
		t.Errorf("LockAFToken() = %+v, %v", got, err)
	}

	mustOK(t, records.DeleteAFToken(ctx, newer.ID))
	checked.hasTokens(t, used(older, signInA))

	for _, id := range []string{newer.ID, pasted} {
		_, err = records.LockAFToken(ctx, id)
		wantIs(t, err, identity.ErrAFTokenNotFound)
	}

	var unnamed identity.AFToken

	unnamed.ID = pasted
	wantIs(t, records.DeleteAFToken(ctx, unnamed.ID), identity.ErrAFTokenNotFound)
	wantIs(t, records.CreateAFToken(ctx, unnamed), identity.ErrInvalid)
}

// Of 100 callers at once, on two servers, one gets a sign-in from a token.
func checkAFTokenOnce(t *testing.T, checked world) {
	t.Helper()

	const callers = 100

	token := checked.newToken(t, 0)
	servers := [serverCount]*store.Store{checked.first, checked.second}
	start, done := make(chan struct{}), make(chan error)

	for index := range callers {
		go func() {
			<-start

			records := servers[index%serverCount]
			signIn := fmt.Sprintf("0b6f0a57-6a2d-5c4e-9d3b-%012d", index)

			// Without a lock first: the one statement alone has to refuse the others.
			done <- checked.handles[index%serverCount].InTx(t.Context(),
				func(ctx context.Context) error {
					err := records.UseAFToken(ctx, used(token, signIn))
					if err != nil {
						return err
					}

					return records.WriteAFSignIn(ctx, signedIn(signIn, 0))
				})
		}()
	}

	close(start)

	won := 0

	for range callers {
		err := <-done
		if err == nil {
			won++
		} else if !errors.Is(err, identity.ErrAFTokenUsed) {
			t.Error(err)
		}
	}

	signIns, err := checked.first.ListAFSignIns(t.Context())
	mustOK(t, err)

	got, err := checked.first.LockAFToken(t.Context(), token.ID)
	mustOK(t, err)

	if won != 1 || len(signIns) != 1 || signIns[0].ID != got.AFID {
		t.Errorf("%d callers won, with sign-ins %+v and token %+v", won, signIns, got)
	}
}

// A token stays used, with what it was used for, when its sign-in is replaced or deleted.
func checkAFTokenStaysUsed(t *testing.T, checked world) {
	t.Helper()

	ctx := t.Context()
	records := checked.first
	token := used(checked.newToken(t, 0), signInA)
	mustOK(t, records.UseAFToken(ctx, token))
	mustOK(t, records.WriteAFSignIn(ctx, signedIn(signInA, 0)))

	checked.staysUsed(t, token, true)

	replacing := signedIn(signInA, time.Hour)
	replacing.KeySHA256 = strings.Repeat("2", len(keyHash))
	mustOK(t, records.WriteAFSignIn(ctx, replacing))
	checked.staysUsed(t, token, false)

	_, err := records.DeleteAFSignIn(ctx, signInA)
	mustOK(t, err)
	checked.staysUsed(t, token, false)
}

// staysUsed checks that the token is as its use left it. A repeat of the same ID and key
// finds its sign-in current only until another key replaces it, or somebody deletes it.
func (checked world) staysUsed(t *testing.T, token identity.AFToken, current bool) {
	t.Helper()

	got, err := checked.first.ReadAFSignIn(t.Context(), token.AFID)
	if err != nil && !errors.Is(err, identity.ErrAFSignInNotFound) {
		t.Fatal(err)
	}

	if (err == nil && got.KeySHA256 == token.KeySHA256) != current {
		t.Errorf("current is not %v: %+v, %v", current, got, err)
	}

	checked.hasTokens(t, token)
	wantIs(t, checked.first.UseAFToken(t.Context(), used(token, signInB)), identity.ErrAFTokenUsed)
}
